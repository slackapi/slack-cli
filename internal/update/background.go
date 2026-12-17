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
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/gofrs/flock"
	"github.com/slackapi/slack-cli/internal/shared"
)

const autoUpdateLockFileName = "autoupdate.lock"

const downloadTimeout = 10 * time.Minute

const lockRetryDelay = 250 * time.Millisecond

var installUpdateFunc = func(ctx context.Context, c *CLIDependency, binaryPath string) error {
	return c.installUpdate(ctx, binaryPath)
}

var versionPattern = regexp.MustCompile(`v\d+\.\d+\.\d+(-[0-9A-Za-z.-]+)?`)

// AutoUpdate installs the targetVersion of the CLI over the currentVersion and records the
// result for the next command to report, including a lock that can't be taken. It returns
// without installing or recording while another update holds the lock next to the binary,
// or when the binary is already updated. The autoupdate log is emptied once the lock is taken
// or fails, so an update that skips while another one holds the lock leaves that update's log.
func AutoUpdate(ctx context.Context, clients *shared.ClientFactory, currentVersion string, targetVersion string) error {
	ctx, cancel := context.WithTimeout(ctx, downloadTimeout)
	defer cancel()
	lock, binaryPath, err := newUpdateLock(ctx, clients)
	if err != nil {
		return err
	}
	locked, err := lock.TryLock()
	if err != nil {
		clearAutoUpdateLog(ctx, clients)
		return recordAutoUpdate(ctx, clients, currentVersion, targetVersion, err)
	}
	if !locked {
		clients.IO.PrintDebug(ctx, "Skipping the update since another update is installing")
		return nil
	}
	defer func() {
		if err := lock.Unlock(); err != nil {
			clients.IO.PrintDebug(ctx, "Failed to release the update lock: %s", err)
		}
	}()
	clearAutoUpdateLog(ctx, clients)
	if isInstalled(ctx, binaryPath, targetVersion) {
		clients.IO.PrintDebug(ctx, "Skipping the update since %s is already installed", targetVersion)
		return nil
	}

	cli := NewCLIDependency(clients, currentVersion)
	cli.releaseInfo = &LatestCLIRelease{Version: targetVersion}
	installErr := installUpdateFunc(ctx, cli, binaryPath)
	return recordAutoUpdate(ctx, clients, currentVersion, targetVersion, installErr)
}

// recordAutoUpdate saves the result of an update from the currentVersion to the targetVersion
// for the next command to report, with the updateErr of an update that failed. It returns the
// updateErr joined with any error from saving the result.
func recordAutoUpdate(ctx context.Context, clients *shared.ClientFactory, currentVersion string, targetVersion string, updateErr error) error {
	result := AutoUpdateResult{
		From: ensureVPrefix(currentVersion),
		To:   ensureVPrefix(targetVersion),
	}
	if updateErr != nil {
		result.Error = updateErr.Error()
	}
	writeErr := writeAutoUpdateResult(ctx, clients, result)
	return errors.Join(updateErr, writeErr)
}

// clearAutoUpdateLog empties the autoupdate log in the logs folder so it holds only the output of
// this update. A log that is missing or can't be emptied is left as it is.
func clearAutoUpdateLog(ctx context.Context, clients *shared.ClientFactory) {
	logsDir, err := clients.Config.SystemConfig.LogsDir(ctx)
	if err != nil {
		clients.IO.PrintDebug(ctx, "Failed to find the update log: %s", err)
		return
	}
	logFile, err := clients.Fs.OpenFile(filepath.Join(logsDir, autoUpdateLogFileName), os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		clients.IO.PrintDebug(ctx, "Failed to clear the update log: %s", err)
		return
	}
	if err := logFile.Close(); err != nil {
		clients.IO.PrintDebug(ctx, "Failed to close the update log: %s", err)
	}
}

// newUpdateLock returns the lock next to the binary in the installation folder, and that binary.
func newUpdateLock(ctx context.Context, clients *shared.ClientFactory) (*flock.Flock, string, error) {
	binaryPath, ok := installScriptPath(ctx, clients)
	if !ok {
		return nil, "", errors.New("the running binary is not in a folder that the installation scripts write to")
	}
	return flock.New(filepath.Join(filepath.Dir(binaryPath), autoUpdateLockFileName)), binaryPath, nil
}

// isInstalled reports whether the binary is at the targetVersion or newer, so an update that
// starts right after another one finished doesn't install again. SLACK_TEST_VERSION is left
// out so the binary reports its own version. A version that can't be read reports false.
func isInstalled(ctx context.Context, binaryPath string, targetVersion string) bool {
	command := exec.CommandContext(ctx, binaryPath, "--version")
	command.Env = slices.DeleteFunc(os.Environ(), func(envar string) bool {
		return strings.HasPrefix(envar, "SLACK_TEST_VERSION=")
	})
	output, err := command.Output()
	if err != nil {
		return false
	}
	installedVersion := versionPattern.FindString(string(output))
	newer, err := SemVerGreaterThan(targetVersion, installedVersion)
	return err == nil && !newer
}
