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

package goutils

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/spf13/afero"
)

const renameAttempts = 5
const staleTempFileAge = time.Minute

var renameRetryDelay = 10 * time.Millisecond
var renameRetriesEnabled = runtime.GOOS == "windows"

// WriteFileAtomic replaces path with data using a temp file and a rename
func WriteFileAtomic(fs afero.Fs, path string, data []byte, perm os.FileMode) (err error) {
	tempPattern := "." + filepath.Base(path) + ".*.tmp"
	removeStaleTempFiles(fs, filepath.Join(filepath.Dir(path), tempPattern))
	if info, statErr := fs.Stat(path); statErr == nil {
		perm = info.Mode().Perm()
	}
	tmp, err := afero.TempFile(fs, filepath.Dir(path), tempPattern)
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	defer func() {
		if err != nil {
			_ = tmp.Close()
			_ = fs.Remove(tmpPath)
		}
	}()
	if _, err = tmp.Write(data); err != nil {
		return err
	}
	if err = tmp.Sync(); err != nil {
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	if err = fs.Chmod(tmpPath, perm); err != nil {
		return err
	}
	return renameWithRetry(fs, tmpPath, path)
}

// removeStaleTempFiles best-effort removes temp files left by a killed write,
// skipping recent ones that another write might still be renaming
func removeStaleTempFiles(fs afero.Fs, pattern string) {
	matches, err := afero.Glob(fs, pattern)
	if err != nil {
		return
	}
	for _, match := range matches {
		info, err := fs.Stat(match)
		if err == nil && time.Since(info.ModTime()) > staleTempFileAge {
			_ = fs.Remove(match)
		}
	}
}

// renameWithRetry retries a rename that Windows denies while another handle
// has the target open
func renameWithRetry(fs afero.Fs, oldpath string, newpath string) error {
	err := fs.Rename(oldpath, newpath)
	for attempt := 1; renameRetriesEnabled && attempt < renameAttempts && errors.Is(err, os.ErrPermission); attempt++ {
		time.Sleep(renameRetryDelay * time.Duration(attempt))
		err = fs.Rename(oldpath, newpath)
	}
	return err
}
