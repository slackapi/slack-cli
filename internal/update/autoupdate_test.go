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
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/require"
)

type testFile struct {
	path    string
	content string
}

type testData struct {
	archiveFiles []testFile
	compressFn   func([]testFile, string, *testing.T)
	archiveName  string
}

func TestDownload(t *testing.T) {
	badCLIDownloadURL := "https://downloads.slack-edge.com/slack-cli/fake.zip"
	dir := t.TempDir()
	dstFilePath := filepath.Join(dir, "slack")
	err := download(t.Context(), badCLIDownloadURL, dstFilePath)
	require.Error(t, err, "Should return an error")
}

func TestUpgradeFromLocalFile_copiesUnlinkableBinary(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows moves the binary to back it up")
	}
	dir := t.TempDir()
	archive := filepath.Join(dir, "slack-v2.0.0.zip")
	zipArchive([]testFile{{path: "slack", content: fmt.Sprintf(scriptTemplate, "v2.0.0")}}, archive, t)
	oldBinary := filepath.Join(dir, "slack")
	require.NoError(t, os.WriteFile(oldBinary, []byte("v1.0.0"), 0700))
	originalLinkFile := linkFile
	t.Cleanup(func() { linkFile = originalLinkFile })
	linkFile = func(src string, dst string) error {
		if src == oldBinary {
			return &os.LinkError{Op: "link", Old: src, New: dst, Err: fs.ErrPermission}
		}
		require.FileExists(t, oldBinary, "the install path holds a binary while the update is placed")
		return os.Link(src, dst)
	}
	err := UpgradeFromLocalFile(cliUpgrade{
		UpgradeArchivePath: archive,
		ExistingBinaryPath: oldBinary,
		ExecutablePath:     oldBinary,
		CurrentVersion:     "v1.0.0",
		NewVersion:         "v2.0.0",
		PrintDebug:         func(string, ...any) {},
	})
	require.NoError(t, err)
	verifyFileContainsVersion(oldBinary, "v2.0.0", t)
	backup := filepath.Join(dir, "bin", "backups", "v1.0.0", "slack")
	verifyFileContainsVersion(backup, "v1.0.0", t)
	info, err := os.Stat(backup)
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0700), info.Mode().Perm())
}

func TestUpgradeFromLocalFile_keepsBinaryWhenBackupFails(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows moves the binary to back it up")
	}
	dir := t.TempDir()
	archive := filepath.Join(dir, "slack-v2.0.0.zip")
	zipArchive([]testFile{{path: "slack", content: fmt.Sprintf(scriptTemplate, "v2.0.0")}}, archive, t)
	oldBinary := filepath.Join(dir, "slack")
	require.NoError(t, os.WriteFile(oldBinary, []byte("v1.0.0"), 0700))
	originalLinkFile := linkFile
	t.Cleanup(func() { linkFile = originalLinkFile })
	linkFile = func(src string, dst string) error {
		if src == oldBinary {
			return &os.LinkError{Op: "link", Old: src, New: dst, Err: fs.ErrInvalid}
		}
		return os.Link(src, dst)
	}
	err := UpgradeFromLocalFile(cliUpgrade{
		UpgradeArchivePath: archive,
		ExistingBinaryPath: oldBinary,
		ExecutablePath:     oldBinary,
		CurrentVersion:     "v1.0.0",
		NewVersion:         "v2.0.0",
		PrintDebug:         func(string, ...any) {},
	})
	require.ErrorIs(t, err, fs.ErrInvalid)
	verifyFileContainsVersion(oldBinary, "v1.0.0", t)
	require.NoFileExists(t, filepath.Join(dir, "bin", "backups", "v1.0.0", "slack"))
}

func TestUpgradeFromLocalFile_windowsKeepsBinaryWhenBackupFails(t *testing.T) {
	dir := t.TempDir()
	archive := filepath.Join(dir, "slack-v2.0.0.zip")
	zipArchive([]testFile{{path: "slack", content: fmt.Sprintf(scriptTemplate, "v2.0.0")}}, archive, t)
	oldBinary := filepath.Join(dir, "slack")
	require.NoError(t, os.WriteFile(oldBinary, []byte("v1.0.0"), 0700))
	originalIsWindows := isWindows
	originalRenameFile := renameFile
	t.Cleanup(func() {
		isWindows = originalIsWindows
		renameFile = originalRenameFile
	})
	isWindows = true
	renameFile = func(src string, dst string) error {
		if src == oldBinary {
			return &os.LinkError{Op: "rename", Old: src, New: dst, Err: fs.ErrInvalid}
		}
		return os.Rename(src, dst)
	}
	err := UpgradeFromLocalFile(cliUpgrade{
		UpgradeArchivePath: archive,
		ExistingBinaryPath: oldBinary,
		ExecutablePath:     oldBinary,
		CurrentVersion:     "v1.0.0",
		NewVersion:         "v2.0.0",
		PrintDebug:         func(string, ...any) {},
	})
	require.ErrorIs(t, err, fs.ErrInvalid)
	verifyFileContainsVersion(oldBinary, "v1.0.0", t)
	require.NoFileExists(t, filepath.Join(dir, "bin", "backups", "v1.0.0", "slack"))
}

func TestUpgradeFromLocalFile_windowsRestoresAfterFailedPlacement(t *testing.T) {
	dir := t.TempDir()
	archive := filepath.Join(dir, "slack-v2.0.0.zip")
	zipArchive([]testFile{{path: "slack", content: fmt.Sprintf(scriptTemplate, "v2.0.0")}}, archive, t)
	oldBinary := filepath.Join(dir, "slack")
	require.NoError(t, os.WriteFile(oldBinary, []byte("v1.0.0"), 0700))
	updatedBinary := filepath.Join(dir, "bin", "v2.0.0", "slack")
	originalIsWindows := isWindows
	originalLinkFile := linkFile
	t.Cleanup(func() {
		isWindows = originalIsWindows
		linkFile = originalLinkFile
	})
	isWindows = true
	linkFile = func(src string, dst string) error {
		if src == updatedBinary {
			return &os.LinkError{Op: "link", Old: src, New: dst, Err: fs.ErrInvalid}
		}
		return os.Link(src, dst)
	}
	err := UpgradeFromLocalFile(cliUpgrade{
		UpgradeArchivePath: archive,
		ExistingBinaryPath: oldBinary,
		ExecutablePath:     oldBinary,
		CurrentVersion:     "v1.0.0",
		NewVersion:         "v2.0.0",
		PrintDebug:         func(string, ...any) {},
	})
	require.ErrorIs(t, err, fs.ErrInvalid)
	verifyFileContainsVersion(oldBinary, "v1.0.0", t)
	require.NoDirExists(t, filepath.Join(dir, "bin", "v2.0.0"))
}

func TestUpgradeFromLocalFile_movesUncopyableBinary(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows moves the binary to back it up")
	}
	dir := t.TempDir()
	archive := filepath.Join(dir, "slack-v2.0.0.zip")
	zipArchive([]testFile{{path: "slack", content: fmt.Sprintf(scriptTemplate, "v2.0.0")}}, archive, t)
	oldBinary := filepath.Join(dir, "slack")
	require.NoError(t, os.WriteFile(oldBinary, []byte("v1.0.0"), 0100))
	originalLinkFile := linkFile
	t.Cleanup(func() { linkFile = originalLinkFile })
	linkFile = func(src string, dst string) error {
		if src == oldBinary {
			return &os.LinkError{Op: "link", Old: src, New: dst, Err: fs.ErrPermission}
		}
		return os.Link(src, dst)
	}
	err := UpgradeFromLocalFile(cliUpgrade{
		UpgradeArchivePath: archive,
		ExistingBinaryPath: oldBinary,
		ExecutablePath:     oldBinary,
		CurrentVersion:     "v1.0.0",
		NewVersion:         "v2.0.0",
		PrintDebug:         func(string, ...any) {},
	})
	require.NoError(t, err)
	verifyFileContainsVersion(oldBinary, "v2.0.0", t)
	info, err := os.Stat(filepath.Join(dir, "bin", "backups", "v1.0.0", "slack"))
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0100), info.Mode().Perm())
}

func TestUpgradeFromLocalFile_keepsBinaryAfterFailedSwap(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows places the update with a hard link instead of a swap")
	}
	dir := t.TempDir()
	archive := filepath.Join(dir, "slack-v2.0.0.zip")
	zipArchive([]testFile{{path: "slack", content: fmt.Sprintf(scriptTemplate, "v2.0.0")}}, archive, t)
	oldBinary := filepath.Join(dir, "slack")
	require.NoError(t, os.WriteFile(oldBinary, []byte("v1.0.0"), 0700))
	require.NoError(t, os.MkdirAll(filepath.Join(dir, ".slack.tmp", "blocked"), 0700))
	err := UpgradeFromLocalFile(cliUpgrade{
		UpgradeArchivePath: archive,
		ExistingBinaryPath: oldBinary,
		ExecutablePath:     oldBinary,
		CurrentVersion:     "v1.0.0",
		NewVersion:         "v2.0.0",
		PrintDebug:         func(string, ...any) {},
	})
	require.Error(t, err)
	verifyFileContainsVersion(oldBinary, "v1.0.0", t)
	verifyFileContainsVersion(filepath.Join(dir, "bin", "backups", "v1.0.0", "slack"), "v1.0.0", t)
}

func TestUpgradeFromLocalFile_multiFile(t *testing.T) {
	oldVersion := "v1.0.1"
	newVersion := "v2.0.0"

	filesToArchive := []testFile{
		{
			path:    "bin/" + testBinaryName,
			content: fmt.Sprintf(scriptTemplate, newVersion),
		},
		{
			path:    "README.md",
			content: "readme file",
		},
		{
			path:    "LICENSE",
			content: "MIT",
		},
	}

	testCases := []testData{
		{
			archiveFiles: filesToArchive,
			archiveName:  "slack-v2.0.0.zip",
			compressFn:   zipArchive,
		},
		{
			archiveFiles: filesToArchive,
			archiveName:  "slack-v2.0.0.tar.gz",
			compressFn:   tarGzArchive,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.archiveName, func(t *testing.T) {
			dir := t.TempDir()
			archivePath := filepath.Join(dir, testCase.archiveName)
			testCase.compressFn(testCase.archiveFiles, archivePath, t)
			oldBinary := filepath.Join(dir, testBinaryName)
			err := os.WriteFile(oldBinary, []byte(fmt.Sprint(oldVersion)), 0700)
			if err != nil {
				t.Errorf("failed to write old binary, %s", err)
				return
			}
			cliUpgradeData := cliUpgrade{
				UpgradeArchivePath: archivePath,
				ExistingBinaryPath: oldBinary,
				ExecutablePath:     oldBinary,
				CurrentVersion:     oldVersion,
				NewVersion:         newVersion,
				PrintDebug:         func(format string, a ...interface{}) {},
			}
			err = UpgradeFromLocalFile(cliUpgradeData)
			if err != nil {
				t.Errorf("upgrade failed: %s", err)
			}

			verifyFileContainsVersion(oldBinary, "2.0.0", t)
			// TODO(mcodik) should this just be bin/2.0.0/slack? it keeps bin/ since its in that dir in the archive
			// compare with TestAutoUpdate_zipFile_singleFile
			fileInVersionedFolder := filepath.Join(dir, "bin", "v2.0.0", "bin", testBinaryName)
			verifyFileContainsVersion(fileInVersionedFolder, "2.0.0", t)
			fileInBackupFolder := filepath.Join(dir, "bin", "backups", "v1.0.1", testBinaryName)
			verifyFileContainsVersion(fileInBackupFolder, "1.0.1", t)
		})
	}
}

func TestUpgradeFromLocalFile_singleFile(t *testing.T) {
	oldVersion := "v1.0.1"
	newVersion := "v2.0.0"

	filesToArchive := []testFile{
		{
			path:    testBinaryName,
			content: fmt.Sprintf(scriptTemplate, newVersion),
		},
	}

	testCases := []testData{
		{
			archiveFiles: filesToArchive,
			archiveName:  "slack-v2.0.0.zip",
			compressFn:   zipArchive,
		},
		{
			archiveFiles: filesToArchive,
			archiveName:  "slack-v2.0.0.tar.gz",
			compressFn:   tarGzArchive,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.archiveName, func(t *testing.T) {
			dir := t.TempDir()
			archivePath := filepath.Join(dir, testCase.archiveName)
			testCase.compressFn(testCase.archiveFiles, archivePath, t)
			oldBinary := filepath.Join(dir, testBinaryName)
			err := os.WriteFile(oldBinary, []byte(fmt.Sprint(oldVersion)), 0700)
			if err != nil {
				t.Errorf("failed to write old binary, %s", err)
				return
			}
			cliUpgradeData := cliUpgrade{
				UpgradeArchivePath: archivePath,
				ExistingBinaryPath: oldBinary,
				ExecutablePath:     oldBinary,
				CurrentVersion:     oldVersion,
				NewVersion:         newVersion,
				PrintDebug:         func(format string, a ...interface{}) {},
			}
			err = UpgradeFromLocalFile(cliUpgradeData)
			if err != nil {
				t.Errorf("upgrade failed: %s", err)
			}

			verifyFileContainsVersion(oldBinary, "2.0.0", t)
			fileInVersionedFolder := filepath.Join(dir, "bin", "v2.0.0", testBinaryName)
			verifyFileContainsVersion(fileInVersionedFolder, "2.0.0", t)
			fileInBackupFolder := filepath.Join(dir, "bin", "backups", "v1.0.1", testBinaryName)
			verifyFileContainsVersion(fileInBackupFolder, "1.0.1", t)
		})
	}
}

func TestUpgradeFromLocalFile_reportsFailedRestore(t *testing.T) {
	dir := t.TempDir()
	archive := filepath.Join(dir, "slack-v2.0.0.zip")
	backup := filepath.Join(dir, "bin", "backups", "v1.0.0", testBinaryName)
	zipArchive([]testFile{{path: testBinaryName, content: fmt.Sprintf(scriptTemplate, "vBadVersion")}}, archive, t)
	oldBinary := filepath.Join(dir, testBinaryName)
	require.NoError(t, os.WriteFile(oldBinary, []byte("v1.0.0"), 0700))
	originalLinkFile := linkFile
	t.Cleanup(func() { linkFile = originalLinkFile })
	linkFile = func(src string, dst string) error {
		if src == backup {
			return &os.LinkError{Op: "link", Old: src, New: dst, Err: fs.ErrNotExist}
		}
		return os.Link(src, dst)
	}
	err := UpgradeFromLocalFile(cliUpgrade{
		UpgradeArchivePath: archive,
		ExistingBinaryPath: oldBinary,
		ExecutablePath:     oldBinary,
		CurrentVersion:     "v1.0.0",
		NewVersion:         "v2.0.0",
		PrintDebug:         func(string, ...any) {},
	})
	require.ErrorIs(t, err, fs.ErrNotExist)
	require.Contains(t, err.Error(), "versions did not match")
	require.Contains(t, err.Error(), "failed to restore the previous version")
	require.Contains(t, err.Error(), backup)
}

func TestUpgradeFromLocalFile_restoresAfterBadUpgrade(t *testing.T) {
	oldVersion := "v1.0.0"
	filesToArchive := []testFile{
		{
			path:    testBinaryName,
			content: fmt.Sprintf(scriptTemplate, "vBadVersion"),
		},
	}
	dir := t.TempDir()
	archivePath := filepath.Join(dir, "slack-v2.0.0.zip")
	zipArchive(filesToArchive, archivePath, t)
	oldBinary := filepath.Join(dir, testBinaryName)
	err := os.WriteFile(oldBinary, []byte(fmt.Sprint(oldVersion)), 0700)
	if err != nil {
		t.Errorf("failed to write old binary, %s", err)
		return
	}
	cliUpgradeData := cliUpgrade{
		UpgradeArchivePath: archivePath,
		ExistingBinaryPath: oldBinary,
		ExecutablePath:     oldBinary,
		CurrentVersion:     oldVersion,
		NewVersion:         "v2.0.0",
		PrintDebug:         func(format string, a ...interface{}) {},
	}
	err = UpgradeFromLocalFile(cliUpgradeData)
	if err == nil {
		t.Errorf("upgrade should have failed due to version mismatch")
	}
	require.Contains(t, err.Error(), "versions did not match")
	verifyFileContainsVersion(oldBinary, oldVersion, t)
}

func TestUpgradeFromLocalFile_restoresAfterFailedPlacement(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows places the update with a hard link instead of a swap")
	}
	if os.Geteuid() == 0 {
		t.Skip("root removes files from a folder without write permission")
	}
	dir := t.TempDir()
	archive := filepath.Join(dir, "slack-v2.0.0.zip")
	zipArchive([]testFile{{path: "slack", content: fmt.Sprintf(scriptTemplate, "v2.0.0")}}, archive, t)
	oldBinary := filepath.Join(dir, "slack")
	require.NoError(t, os.WriteFile(oldBinary, []byte("v1.0.0"), 0700))
	updatedBinary := filepath.Join(dir, "bin", "v2.0.0", "slack")
	originalLinkFile := linkFile
	t.Cleanup(func() { linkFile = originalLinkFile })
	linkFile = func(src string, dst string) error {
		if src == updatedBinary {
			require.NoError(t, os.Remove(oldBinary))
			require.NoError(t, os.Chmod(filepath.Dir(updatedBinary), 0500))
			t.Cleanup(func() { _ = os.Chmod(filepath.Dir(updatedBinary), 0700) })
			return &os.LinkError{Op: "link", Old: src, New: dst, Err: fs.ErrInvalid}
		}
		return os.Link(src, dst)
	}
	err := UpgradeFromLocalFile(cliUpgrade{
		UpgradeArchivePath: archive,
		ExistingBinaryPath: oldBinary,
		ExecutablePath:     oldBinary,
		CurrentVersion:     "v1.0.0",
		NewVersion:         "v2.0.0",
		PrintDebug:         func(string, ...any) {},
	})
	require.ErrorIs(t, err, fs.ErrInvalid)
	require.ErrorIs(t, err, fs.ErrPermission)
	require.Contains(t, err.Error(), "restored the previous version, but failed to remove the extracted update")
	require.NotContains(t, err.Error(), "failed to restore the previous version")
	verifyFileContainsVersion(oldBinary, "v1.0.0", t)
}

func TestUpgradeFromLocalFile_retriesAfterRestore(t *testing.T) {
	dir := t.TempDir()
	oldBinary := filepath.Join(dir, testBinaryName)
	require.NoError(t, os.WriteFile(oldBinary, []byte("v1.0.0"), 0700))
	upgrade := func(version string, content string) error {
		archive := filepath.Join(dir, "slack-"+version+".zip")
		zipArchive([]testFile{{path: testBinaryName, content: content}}, archive, t)
		return UpgradeFromLocalFile(cliUpgrade{
			UpgradeArchivePath: archive,
			ExistingBinaryPath: oldBinary,
			ExecutablePath:     oldBinary,
			CurrentVersion:     "v1.0.0",
			NewVersion:         version,
			PrintDebug:         func(string, ...any) {},
		})
	}
	require.Error(t, upgrade("v2.0.0", fmt.Sprintf(scriptTemplate, "vBadVersion")))
	require.NoError(t, upgrade("v2.0.1", fmt.Sprintf(scriptTemplate, "v2.0.1")))
	verifyFileContainsVersion(oldBinary, "v2.0.1", t)
}

func verifyFileContainsVersion(file, version string, t *testing.T) {
	contents, err := os.ReadFile(file)
	if err != nil {
		t.Errorf("couldnt read file: %s", err)
		return
	}
	strContents := string(contents)
	require.Contains(t, strContents, version,
		"expected file %s to contain %s, but instead was '%s'", file, version, strContents)
}

// zip creates a new zip archive at destination containing a single
// file at path with the given contents
func zipArchive(files []testFile, destination string, t *testing.T) {
	destFile, err := os.OpenFile(destination, os.O_WRONLY|os.O_TRUNC|os.O_CREATE, 0600)
	if err != nil {
		t.Errorf("failed open zip: %s", err.Error())
		return
	}
	defer destFile.Close()
	w := zip.NewWriter(destFile)
	for _, testFile := range files {
		header := &zip.FileHeader{}
		header.Name = testFile.path
		header.SetMode(0777)
		f, err := w.CreateHeader(header)
		if err != nil {
			t.Errorf("failed to add to zip: %s", err.Error())
			return
		}
		_, err = f.Write([]byte(testFile.content))
		if err != nil {
			t.Errorf("failed to write file: %s", err.Error())
			return
		}
	}
	err = w.Close()
	if err != nil {
		t.Errorf("failed to close file: %s", err.Error())
	}
}

func tarGzArchive(files []testFile, destination string, t *testing.T) {
	destFile, err := os.Create(destination)
	if err != nil {
		t.Errorf("failed open tar.gz: %s", err.Error())
		return
	}
	defer destFile.Close()
	gw := gzip.NewWriter(destFile)
	defer gw.Close()
	tw := tar.NewWriter(gw)
	defer tw.Close()

	for _, file := range files {
		contentBytes := []byte(file.content)
		header := &tar.Header{
			Name: file.path,
			Size: int64(len(contentBytes)),
			Mode: 0777,
		}
		err = tw.WriteHeader(header)
		if err != nil {
			t.Errorf("error writing header: %s", err)
			return
		}
		rdr := bytes.NewReader(contentBytes)
		_, err = io.Copy(tw, rdr)
		if err != nil {
			t.Errorf("error writing file: %s", err)
			return
		}
	}
}
