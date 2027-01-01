// Copyright 2022-2026 Salesforce, Inc.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package update

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/slackapi/slack-cli/internal/goutils"
	"github.com/slackapi/slack-cli/internal/slackerror"
	"github.com/slackapi/slack-cli/internal/style"
)

type cliUpgrade struct {
	// The path to the compressed file we've downloaded that contains the new CLI to install.
	// The backup and new version directories are created in the same directory as this file.
	// This file will be removed after extraction.
	UpgradeArchivePath string
	// The resolved path to the existing binary we're going to upgrade. This file will be replaced
	// with a hard link to the new binary, after its been copied to the backup directory.
	ExistingBinaryPath string
	// The path to the current executable, which is the same resolved binary as ExistingBinaryPath.
	// After upgrade, we'll run the `version` command against this executable and verify the
	// reported version matches `NewVersion`.
	ExecutablePath string
	// The version of the current binary being upgraded.
	CurrentVersion string
	// The new version of the binary.
	NewVersion string

	// A debug logging function, to cut down on dependencies being passed around
	PrintDebug func(format string, a ...any)
}

// InstallUpdate waits for another update to finish, then installs the latest version of the CLI
// unless the binary already reports it. A lock that can't be taken doesn't block the install.
func (c *CLIDependency) InstallUpdate(ctx context.Context) error {
	lock, binaryPath, err := newUpdateLock(ctx, c.clients)
	if err != nil {
		return slackerror.Wrap(err, slackerror.ErrCLIAutoUpdate)
	}
	locked, err := lock.TryLock()
	if err != nil {
		c.clients.IO.PrintDebug(ctx, "Installing without the update lock: %s", err)
		return installUpdateFunc(ctx, c, binaryPath)
	}
	if !locked {
		c.clients.IO.PrintInfo(ctx, false, "%s", style.Indent(style.Secondary("Waiting for another update to finish...")))
		if _, err := lock.TryLockContext(ctx, lockRetryDelay); err != nil {
			return slackerror.Wrap(err, slackerror.ErrCLIAutoUpdate)
		}
	}
	defer func() {
		if err := lock.Unlock(); err != nil {
			c.clients.IO.PrintDebug(ctx, "Failed to release the update lock: %s", err)
		}
	}()
	if isInstalled(ctx, binaryPath, c.releaseInfo.Version) {
		c.clients.IO.PrintInfo(ctx, false, "%s You are using the latest Slack CLI version", style.Green("✔"))
		return nil
	}
	return installUpdateFunc(ctx, c, binaryPath)
}

// installUpdate grabs the latest version of the CLI binary and installs it over the binaryPath
func (c *CLIDependency) installUpdate(ctx context.Context, binaryPath string) error {
	fmt.Print(style.SectionSecondaryf("Starting the auto-update..."))

	fmt.Print(style.SectionSecondaryf("Downloading version %s...", c.releaseInfo.Version))

	architecture := runtime.GOARCH
	operatingSys := runtime.GOOS
	c.clients.IO.PrintDebug(ctx, "Architecture: %s\nOS: %s", architecture, operatingSys)
	fileName, err := getUpdateFileName(c.releaseInfo.Version, operatingSys, architecture)
	if err != nil {
		return err
	}

	c.clients.IO.PrintDebug(ctx, "Downloading %s", fileName)

	link := "https://downloads.slack-edge.com/slack-cli/" + fileName

	configDir, err := c.clients.Config.SystemConfig.SlackConfigDir(ctx)
	if err != nil {
		err = slackerror.Wrapf(err, "failed to get config directory")
		return slackerror.Wrapf(err, slackerror.ErrCLIAutoUpdate)
	}

	c.clients.IO.PrintDebug(ctx, "Downloading cli from %s", link)
	dstFilePath := path.Join(configDir, fileName)
	err = download(ctx, link, dstFilePath)
	if err != nil {
		err = slackerror.Wrapf(err, "failed to download the binary")
		return slackerror.Wrapf(err, slackerror.ErrCLIAutoUpdate)
	}
	c.clients.IO.PrintDebug(ctx, "Downloaded to: %s", dstFilePath)

	fmt.Print(style.SectionSecondaryf("Found current install path: %s", binaryPath))

	cliUpgradeData := cliUpgrade{
		UpgradeArchivePath: dstFilePath,
		CurrentVersion:     c.version,
		NewVersion:         c.releaseInfo.Version,
		ExecutablePath:     binaryPath,
		ExistingBinaryPath: binaryPath,
		PrintDebug: func(format string, a ...any) {
			c.clients.IO.PrintDebug(ctx, format, a...)
		},
	}

	return UpgradeFromLocalFile(cliUpgradeData)
}

// UpgradeFromLocalFile performs an upgrade given an upgrade configuration.
func UpgradeFromLocalFile(cliUpgradeData cliUpgrade) error {

	baseDir := filepath.Dir(cliUpgradeData.UpgradeArchivePath)

	// Folder in the Slack config folder that contains the different versions of the CLI
	binaryFolderPath := filepath.Join(baseDir, "bin")
	updatedBinaryFolderPath := filepath.Join(binaryFolderPath, cliUpgradeData.NewVersion)

	fmt.Print(style.SectionSecondaryf("Extracting the download: %s", updatedBinaryFolderPath))
	updatedBinaryPath, err := ExtractArchive(cliUpgradeData.UpgradeArchivePath, updatedBinaryFolderPath)
	if err != nil {
		err = slackerror.Wrapf(err, "failed to extract the upgrade archive")
		return slackerror.Wrapf(err, slackerror.ErrCLIAutoUpdate)
	}

	// Deletes the archive file after extraction
	err = os.Remove(cliUpgradeData.UpgradeArchivePath)
	if err != nil {
		err = slackerror.Wrapf(err, "failed to remove the downloaded archive")
		return slackerror.Wrapf(err, slackerror.ErrCLIAutoUpdate)
	}

	backupPathToOldBinary, err := backupBinary(cliUpgradeData, binaryFolderPath)
	if err != nil {
		err = slackerror.Wrapf(err, "failed to backup binary")
		return slackerror.Wrapf(err, slackerror.ErrCLIAutoUpdate)
	}

	fmt.Print(style.SectionSecondaryf("Updating to version %s: %s", cliUpgradeData.NewVersion, cliUpgradeData.ExistingBinaryPath))

	cliUpgradeData.PrintDebug("Creating hardlink for updated %s binary to %s and placing it in %s",
		cliUpgradeData.NewVersion, updatedBinaryPath, cliUpgradeData.ExistingBinaryPath)
	if isWindows {
		err = linkFile(updatedBinaryPath, cliUpgradeData.ExistingBinaryPath)
	} else {
		err = replaceFile(updatedBinaryPath, cliUpgradeData.ExistingBinaryPath)
	}
	if err != nil {
		err = slackerror.Wrapf(err, "failed to place the updated binary")
		if _, statErr := os.Lstat(cliUpgradeData.ExistingBinaryPath); errors.Is(statErr, fs.ErrNotExist) {
			restoreErr := restoreBinary(updatedBinaryFolderPath, backupPathToOldBinary, cliUpgradeData.ExistingBinaryPath)
			if restoreErr != nil {
				return slackerror.Wrapf(errors.Join(err, restoreErr), slackerror.ErrCLIAutoUpdate)
			}
		}
		return slackerror.Wrapf(err, slackerror.ErrCLIAutoUpdate)
	}

	binaryName := filepath.Base(cliUpgradeData.ExistingBinaryPath)
	cliUpgradeData.PrintDebug("Successfully updated %s from %s to %s", binaryName, cliUpgradeData.CurrentVersion, cliUpgradeData.NewVersion)
	fmt.Print(style.SectionSecondaryf("Successfully updated to version %s", cliUpgradeData.NewVersion))

	err = verifyUpgrade(cliUpgradeData)
	if err != nil {
		err = slackerror.Wrapf(err, "failed to verify new install")
		restoreErr := restoreBinary(updatedBinaryFolderPath, backupPathToOldBinary, cliUpgradeData.ExistingBinaryPath)
		if restoreErr != nil {
			return slackerror.Wrapf(errors.Join(err, restoreErr), slackerror.ErrCLIAutoUpdate)
		}
		return err
	}

	return nil
}

// download does an HTTP GET to the given url and places its response payload in dstFilePath
func download(ctx context.Context, url string, dstFilePath string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}

	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		err = slackerror.Wrapf(err, "http status code %d, not 200", resp.StatusCode)
		return slackerror.Wrap(err, slackerror.ErrCLIAutoUpdate)
	}

	// Create the file
	out, err := os.Create(dstFilePath)
	if err != nil {
		return err
	}
	defer out.Close()

	// Write the body to file
	_, err = io.Copy(out, resp.Body)
	if err != nil {
		return err
	}

	return err
}

// backupBinary links the existing binary into a backups folder in binaryFolderPath, returning a path to the backed up binary.
// A binary that can't be linked, like one owned by another user on Linux with protected hard links, is copied instead,
// and moved when it can't be copied either. Windows moves the binary, since a running binary there can't be replaced
// until it's moved.
func backupBinary(cliUpgradeData cliUpgrade, binaryFolderPath string) (string, error) {
	// Create folder for the current binary to be moved to
	backupFolderForOldBinaries := filepath.Join(binaryFolderPath, "backups")
	backupFolderForCurrentBinary := filepath.Join(backupFolderForOldBinaries, cliUpgradeData.CurrentVersion)
	fmt.Print(style.SectionSecondaryf("Backing up current install: %s", backupFolderForCurrentBinary))

	err := os.MkdirAll(backupFolderForCurrentBinary, os.ModePerm)
	if err != nil {
		err = slackerror.Wrapf(err, "failed to make backup directory")
		return "", slackerror.Wrapf(err, slackerror.ErrCLIAutoUpdate)
	}

	binaryName := filepath.Base(cliUpgradeData.ExistingBinaryPath)
	cliUpgradeData.PrintDebug("Binary Name: %s", binaryName)

	newPathToOldBinary := filepath.Join(backupFolderForOldBinaries, cliUpgradeData.CurrentVersion, binaryName)
	if isWindows {
		err = renameFile(cliUpgradeData.ExistingBinaryPath, newPathToOldBinary)
	} else {
		err = replaceFile(cliUpgradeData.ExistingBinaryPath, newPathToOldBinary)
		if errors.Is(err, fs.ErrPermission) {
			err = replaceFileWithCopy(cliUpgradeData.ExistingBinaryPath, newPathToOldBinary)
		}
		if errors.Is(err, fs.ErrPermission) {
			err = os.Rename(cliUpgradeData.ExistingBinaryPath, newPathToOldBinary)
		}
	}
	if err != nil {
		err = slackerror.Wrapf(err, "failed to back up current binary")
		return "", slackerror.Wrapf(err, slackerror.ErrCLIAutoUpdate)
	}
	cliUpgradeData.PrintDebug("Backed up old %s binary from %s to: %s", cliUpgradeData.CurrentVersion, cliUpgradeData.ExistingBinaryPath, newPathToOldBinary)
	return newPathToOldBinary, nil
}

// replaceFileWithCopy copies src with its mode to a temporary name next to dst and then renames it over dst, so
// dst always holds either its old file or a full copy of src.
func replaceFileWithCopy(src string, dst string) error {
	info, err := os.Stat(src)
	if err != nil {
		return err
	}
	tempPath := filepath.Join(filepath.Dir(dst), "."+filepath.Base(dst)+".tmp")
	defer func() {
		_ = os.Remove(tempPath)
	}()
	if err := goutils.Copy(src, tempPath); err != nil {
		return err
	}
	if err := os.Chmod(tempPath, info.Mode()); err != nil {
		return err
	}
	return os.Rename(tempPath, dst)
}

// linkFile creates hard links for replaceFile and Windows placement, and tests can replace it
var linkFile = os.Link

// renameFile moves the binary to its backup on Windows, and tests can replace it
var renameFile = os.Rename

// isWindows selects the Windows backup and placement branches, and tests can replace it
var isWindows = runtime.GOOS == "windows"

// replaceFile hard links src to a temporary name next to dst and then renames it over dst, so dst
// always holds either its old file or src. A temporary file left from an interrupted swap is replaced.
func replaceFile(src string, dst string) error {
	tempPath := filepath.Join(filepath.Dir(dst), "."+filepath.Base(dst)+".tmp")
	if err := os.Remove(tempPath); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := linkFile(src, tempPath); err != nil {
		return err
	}
	defer func() {
		_ = os.Remove(tempPath)
	}()
	return os.Rename(tempPath, dst)
}

// restoreBinary undoes a partial upgrade and replaces the old binary in its original location before it
// removes the extracted update, so a failed cleanup still leaves the previous version in place. A backup
// that can't be linked, like one owned by another user on Linux with protected hard links, is moved back.
func restoreBinary(updatedBinaryFolderPath string, newPathToOldBinary string, originalOldBinaryLocation string) error {
	err := replaceFile(newPathToOldBinary, originalOldBinaryLocation)
	if errors.Is(err, fs.ErrPermission) {
		err = os.Rename(newPathToOldBinary, originalOldBinaryLocation)
	}
	if err != nil {
		return fmt.Errorf("failed to restore the previous version: %w", err)
	}
	if err := os.RemoveAll(updatedBinaryFolderPath); err != nil {
		return fmt.Errorf("restored the previous version, but failed to remove the extracted update: %w", err)
	}
	return nil
}

// getUpdateFilename returns name of the archive that contains the upgrade for
// the given version and OS.
//
// All possible OS/architecture combinations can be listed with the command:
//
//	go tool dist list | column -c 75 | column -t
func getUpdateFileName(version, operatingSys, architecture string) (filename string, err error) {
	switch operatingSys {
	case "darwin":
		switch architecture {
		case "amd64":
			filename = fmt.Sprintf("slack_cli_%s_macOS_amd64.zip", version)
		case "arm64":
			filename = fmt.Sprintf("slack_cli_%s_macOS_arm64.zip", version)
		default:
			filename = fmt.Sprintf("slack_cli_%s_macOS_64-bit.zip", version)
		}
	case "linux":
		switch architecture {
		case "amd64":
			filename = fmt.Sprintf("slack_cli_%s_linux_amd64.tar.gz", version)
		case "arm64":
			filename = fmt.Sprintf("slack_cli_%s_linux_arm64.tar.gz", version)
		default:
			filename = fmt.Sprintf("slack_cli_%s_linux_64-bit.tar.gz", version)
		}
	case "windows":
		filename = fmt.Sprintf("slack_cli_%s_windows_64-bit.zip", version)
	default:
		err = slackerror.New(fmt.Sprintf("auto-updating for the operating system (%s) is unsupported", operatingSys))
		err = slackerror.Wrapf(err, slackerror.ErrCLIAutoUpdate)
	}
	return
}

// verifyUpgrade runs the `version` command on the newly upgraded binary and ensures that it returns the expected version number
func verifyUpgrade(cliUpgradeData cliUpgrade) error {
	command := exec.Command(cliUpgradeData.ExecutablePath, "--version")

	envars := os.Environ()

	// We remove the SLACK_TEST_VERSION env var from the environment, so that the version check will not fail
	for i, envar := range envars {
		// replace the env var we want to remove with the last element, then remove the last element
		if strings.Contains(envar, "SLACK_TEST_VERSION") {
			envars[i] = envars[len(envars)-1]
			envars = envars[:len(envars)-1]
		}
	}

	// we clear the environment variables here to avoid having them passed to the new binary when it's tested
	// this is particularly relevant when the SLACK_TEST_VERSION var is set to mock a version
	command.Env = envars

	commandOutput, err := command.CombinedOutput()

	if err != nil {
		if exitError, ok := err.(*exec.ExitError); ok {
			err = slackerror.New(fmt.Sprintf("running '%s version' after upgrade failed with error: %d.",
				cliUpgradeData.ExecutablePath, exitError.ExitCode()))
			return slackerror.Wrapf(err, slackerror.ErrCLIAutoUpdate)
		}
	}

	cliUpgradeData.PrintDebug("Output of %s %s: \n \n %s", command.Args[0], command.Args[1], string(commandOutput))

	fmt.Print(style.SectionSecondaryf("Verifying the update..."))
	versionMatches := strings.Contains(string(commandOutput), cliUpgradeData.NewVersion)
	if !versionMatches {
		err = slackerror.New(fmt.Sprintf("versions did not match. Expected version %s was not in the version output: %s.",
			cliUpgradeData.NewVersion, string(commandOutput)))
		return slackerror.Wrapf(err, slackerror.ErrCLIAutoUpdate)
	}

	return nil
}
