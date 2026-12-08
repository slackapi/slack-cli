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
	"testing"
	"time"

	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type failingFs struct {
	afero.Fs
	failWrite  bool
	failRename bool
}

type failingWriteFile struct {
	afero.File
}

func (f failingWriteFile) Write([]byte) (int, error) {
	return 0, errors.New("disk full")
}

func (f *failingFs) OpenFile(name string, flag int, perm os.FileMode) (afero.File, error) {
	file, err := f.Fs.OpenFile(name, flag, perm)
	if err != nil || !f.failWrite {
		return file, err
	}
	return failingWriteFile{file}, nil
}

func (f *failingFs) Rename(oldname string, newname string) error {
	if f.failRename {
		return errors.New("rename failed")
	}
	return f.Fs.Rename(oldname, newname)
}

func Test_WriteFileAtomic(t *testing.T) {
	original := []byte(`{"apps":{"T123":{"app_id":"A123","team_id":"T123"}}}`)
	tests := map[string]struct {
		failWrite  bool
		failRename bool
		existing   []byte
		expected   []byte
		expectErr  bool
	}{
		"creates a missing file": {
			expected: []byte(`{}`),
		},
		"replaces an existing file": {
			existing: original,
			expected: []byte(`{}`),
		},
		"keeps the original when the write fails": {
			failWrite: true,
			existing:  original,
			expected:  original,
			expectErr: true,
		},
		"keeps the original when the rename fails": {
			failRename: true,
			existing:   original,
			expected:   original,
			expectErr:  true,
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			memFs := afero.NewMemMapFs()
			dir := filepath.Join("project", ".slack")
			path := filepath.Join(dir, "apps.json")
			require.NoError(t, memFs.MkdirAll(dir, 0755))
			if tc.existing != nil {
				require.NoError(t, afero.WriteFile(memFs, path, tc.existing, 0600))
			}
			fs := &failingFs{Fs: memFs, failWrite: tc.failWrite, failRename: tc.failRename}

			err := WriteFileAtomic(fs, path, []byte(`{}`), 0600)
			if tc.expectErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
			contents, err := afero.ReadFile(memFs, path)
			require.NoError(t, err)
			assert.Equal(t, string(tc.expected), string(contents))
			entries, err := afero.ReadDir(memFs, dir)
			require.NoError(t, err)
			require.Len(t, entries, 1)
			assert.Equal(t, "apps.json", entries[0].Name())
		})
	}
}

func Test_WriteFileAtomic_KeepsPermissions(t *testing.T) {
	fs := afero.NewMemMapFs()
	path := filepath.Join("project", ".slack", "apps.json")
	require.NoError(t, fs.MkdirAll(filepath.Dir(path), 0755))
	require.NoError(t, afero.WriteFile(fs, path, []byte(`{}`), 0644))

	require.NoError(t, WriteFileAtomic(fs, path, []byte(`{"apps":{}}`), 0600))

	info, err := fs.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0644), info.Mode().Perm())
}

func Test_WriteFileAtomic_RemovesStaleTempFiles(t *testing.T) {
	fs := afero.NewMemMapFs()
	dir := filepath.Join("project", ".slack")
	path := filepath.Join(dir, "apps.json")
	stalePath := filepath.Join(dir, ".apps.json.111.tmp")
	recentPath := filepath.Join(dir, ".apps.json.222.tmp")
	otherPath := filepath.Join(dir, ".apps.dev.json.333.tmp")
	require.NoError(t, fs.MkdirAll(dir, 0755))
	old := time.Now().Add(-time.Hour)
	for _, tempPath := range []string{stalePath, recentPath, otherPath} {
		require.NoError(t, afero.WriteFile(fs, tempPath, []byte(`{`), 0600))
	}
	require.NoError(t, fs.Chtimes(stalePath, old, old))
	require.NoError(t, fs.Chtimes(otherPath, old, old))

	require.NoError(t, WriteFileAtomic(fs, path, []byte(`{}`), 0600))

	entries, err := afero.ReadDir(fs, dir)
	require.NoError(t, err)
	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	assert.ElementsMatch(t, []string{"apps.json", ".apps.json.222.tmp", ".apps.dev.json.333.tmp"}, names)
}

type deniedRenameFs struct {
	afero.Fs
	denials int
	renames int
}

func (f *deniedRenameFs) Rename(oldname string, newname string) error {
	f.renames++
	if f.renames <= f.denials {
		return &os.LinkError{Op: "rename", Old: oldname, New: newname, Err: os.ErrPermission}
	}
	return f.Fs.Rename(oldname, newname)
}

func Test_renameWithRetry(t *testing.T) {
	tests := map[string]struct {
		retriesEnabled  bool
		denials         int
		expectedRenames int
		expectErr       bool
	}{
		"retries a denied rename until it succeeds": {
			retriesEnabled:  true,
			denials:         2,
			expectedRenames: 3,
		},
		"gives up after the last attempt": {
			retriesEnabled:  true,
			denials:         renameAttempts,
			expectedRenames: renameAttempts,
			expectErr:       true,
		},
		"does not retry when retries are disabled": {
			denials:         1,
			expectedRenames: 1,
			expectErr:       true,
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			originalEnabled, originalDelay := renameRetriesEnabled, renameRetryDelay
			renameRetriesEnabled, renameRetryDelay = tc.retriesEnabled, 0
			defer func() { renameRetriesEnabled, renameRetryDelay = originalEnabled, originalDelay }()
			fs := &deniedRenameFs{Fs: afero.NewMemMapFs(), denials: tc.denials}
			require.NoError(t, afero.WriteFile(fs, "old.json", []byte(`{}`), 0600))

			err := renameWithRetry(fs, "old.json", "new.json")
			if tc.expectErr {
				require.ErrorIs(t, err, os.ErrPermission)
			} else {
				require.NoError(t, err)
			}
			assert.Equal(t, tc.expectedRenames, fs.renames)
		})
	}
}
