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
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/gofrs/flock"
	"github.com/slackapi/slack-cli/internal/config"
	"github.com/slackapi/slack-cli/internal/shared"
	"github.com/slackapi/slack-cli/internal/slackcontext"
	"github.com/slackapi/slack-cli/internal/slackdeps"
	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func Test_AutoUpdate(t *testing.T) {
	tests := map[string]struct {
		installedVersion string
		lockHeld         bool
		movedBinary      bool
		readOnlyFolder   bool
		installErr       error
		attempts         int
		expectedCalls    int
		expectedResult   *AutoUpdateResult
		expectedErr      error
		expectedLog      string
	}{
		"records the new version after installing": {
			installedVersion: "v4.11.0",
			attempts:         1,
			expectedCalls:    1,
			expectedResult:   &AutoUpdateResult{From: "v4.11.0", To: "v4.12.0"},
		},
		"records the error when the install fails": {
			installedVersion: "v4.11.0",
			installErr:       errors.New("permission denied"),
			attempts:         1,
			expectedCalls:    1,
			expectedResult:   &AutoUpdateResult{From: "v4.11.0", To: "v4.12.0", Error: "permission denied"},
			expectedErr:      errors.New("permission denied"),
		},
		"records the error when the lock can't be taken": {
			installedVersion: "v4.11.0",
			readOnlyFolder:   true,
			attempts:         1,
			expectedCalls:    0,
			expectedResult:   &AutoUpdateResult{From: "v4.11.0", To: "v4.12.0"},
			expectedErr:      errors.New("permission denied"),
		},
		"skips while another update holds the lock": {
			installedVersion: "v4.11.0",
			lockHeld:         true,
			attempts:         1,
			expectedCalls:    0,
			expectedResult:   nil,
			expectedLog:      "output of an earlier update\n",
		},
		"skips an update that starts after another one installed": {
			installedVersion: "v4.11.0",
			attempts:         2,
			expectedCalls:    1,
			expectedResult:   &AutoUpdateResult{From: "v4.11.0", To: "v4.12.0"},
		},
		"skips when another update moved the binary": {
			installedVersion: "v4.11.0",
			lockHeld:         true,
			movedBinary:      true,
			attempts:         1,
			expectedCalls:    0,
			expectedResult:   nil,
			expectedErr:      errors.New("the running binary is not in a folder that the installation scripts write to"),
			expectedLog:      "output of an earlier update\n",
		},
		"skips when a newer version is installed": {
			installedVersion: "v4.13.0",
			attempts:         1,
			expectedCalls:    0,
			expectedResult:   nil,
			expectedLog:      "output of an earlier update\n",
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := slackcontext.MockContext(t.Context())
			homeDir := t.TempDir()
			binaryPath := filepath.Join(homeDir, ".slack", "bin", testBinaryName)
			executablePath := binaryPath
			if tc.movedBinary {
				executablePath = filepath.Join(homeDir, ".slack", "bin", "backups", "v4.11.0", testBinaryName)
			}
			require.NoError(t, os.MkdirAll(filepath.Dir(executablePath), 0o755))
			require.NoError(t, os.WriteFile(executablePath, fmt.Appendf(nil, scriptTemplate, "Using slack "+tc.installedVersion), 0o755))
			lockPath := filepath.Join(filepath.Dir(binaryPath), "autoupdate.lock")
			if tc.readOnlyFolder {
				if runtime.GOOS == "windows" || os.Geteuid() == 0 {
					t.Skip("directory permissions are not enforced here")
				}
				binaryDir := filepath.Dir(binaryPath)
				require.NoError(t, os.Chmod(binaryDir, 0o555))
				t.Cleanup(func() { _ = os.Chmod(binaryDir, 0o755) })
			}
			clientsMock := shared.NewClientsMock()
			clientsMock.Os.On("Executable").Return(executablePath, nil)
			clientsMock.Os.On("UserHomeDir").Return(homeDir, nil)
			clientsMock.AddDefaultMocks()
			clients := shared.NewClientFactory(clientsMock.MockClientFactory())
			logsDir, err := clients.Config.SystemConfig.LogsDir(ctx)
			require.NoError(t, err)
			logPath := filepath.Join(logsDir, "autoupdate.log")
			require.NoError(t, afero.WriteFile(clients.Fs, logPath, []byte("output of an earlier update\n"), 0o600))
			holder := flock.New(lockPath)
			if tc.lockHeld {
				locked, err := holder.TryLock()
				require.NoError(t, err)
				require.True(t, locked)
			}
			calls := 0
			originalInstallUpdateFunc := installUpdateFunc
			t.Cleanup(func() {
				installUpdateFunc = originalInstallUpdateFunc
			})
			installUpdateFunc = func(ctx context.Context, c *CLIDependency, installPath string) error {
				calls++
				resolvedBinaryPath, err := filepath.EvalSymlinks(binaryPath)
				require.NoError(t, err)
				assert.Equal(t, resolvedBinaryPath, installPath, "installs over the binary that took the lock")
				assert.Equal(t, "v4.11.0", c.version)
				assert.Equal(t, "4.12.0", c.releaseInfo.Version)
				_, hasDeadline := ctx.Deadline()
				assert.True(t, hasDeadline, "the install has a deadline")
				locked, err := flock.New(lockPath).TryLock()
				require.NoError(t, err)
				assert.False(t, locked, "the lock is held while installing")
				logs, err := afero.ReadFile(clients.Fs, logPath)
				require.NoError(t, err)
				assert.Empty(t, logs, "the log is cleared before installing")
				if tc.installErr != nil {
					return tc.installErr
				}
				return os.WriteFile(binaryPath, fmt.Appendf(nil, scriptTemplate, "Using slack v4.12.0"), 0o755)
			}
			var updateErr error
			for range tc.attempts {
				updateErr = AutoUpdate(ctx, clients, "v4.11.0", "4.12.0")
			}
			if tc.expectedErr != nil {
				assert.ErrorContains(t, updateErr, tc.expectedErr.Error())
			} else {
				assert.NoError(t, updateErr)
			}
			assert.Equal(t, tc.expectedCalls, calls)
			logs, err := afero.ReadFile(clients.Fs, logPath)
			require.NoError(t, err)
			assert.Equal(t, tc.expectedLog, string(logs))
			result, err := readAutoUpdateResult(ctx, clients)
			require.NoError(t, err)
			if tc.readOnlyFolder {
				assert.Equal(t, tc.expectedResult.From, result.From)
				assert.Equal(t, tc.expectedResult.To, result.To)
				assert.Contains(t, result.Error, tc.expectedErr.Error())
				return
			}
			assert.Equal(t, tc.expectedResult, result)
			require.NoError(t, holder.Unlock())
			assert.FileExists(t, lockPath, "the lock file stays after unlocking")
			releasedLock := flock.New(lockPath)
			locked, err := releasedLock.TryLock()
			require.NoError(t, err)
			assert.True(t, locked, "the lock is released afterwards")
			require.NoError(t, releasedLock.Unlock())
		})
	}
}

func Test_clearAutoUpdateLog(t *testing.T) {
	ctx := slackcontext.MockContext(t.Context())
	logsDir := t.TempDir()
	logPath := filepath.Join(logsDir, "autoupdate.log")
	logFile, err := os.OpenFile(logPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	require.NoError(t, err)
	t.Cleanup(func() { _ = logFile.Close() })
	_, err = logFile.WriteString("output of an earlier update\n")
	require.NoError(t, err)
	clientsMock := shared.NewClientsMock()
	clientsMock.AddDefaultMocks()
	clients := shared.NewClientFactory(clientsMock.MockClientFactory())
	clients.Fs = slackdeps.NewFs()
	systemConfigMock := &config.SystemConfigMock{}
	systemConfigMock.On("LogsDir", mock.Anything).Return(logsDir, nil)
	clients.Config.SystemConfig = systemConfigMock

	clearAutoUpdateLog(ctx, clients)
	_, err = logFile.WriteString("output of this update\n")
	require.NoError(t, err)

	logs, err := os.ReadFile(logPath)
	require.NoError(t, err)
	assert.Equal(t, "output of this update\n", string(logs), "writes from the open append handle start the emptied log")
}
