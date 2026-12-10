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

//go:build windows

package update

import (
	"os"
	"os/exec"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/windows"
)

func Test_startDetached(t *testing.T) {
	breakawayFlags := uint32(windows.CREATE_NO_WINDOW | windows.CREATE_NEW_PROCESS_GROUP | windows.CREATE_BREAKAWAY_FROM_JOB)
	withinJobFlags := uint32(windows.CREATE_NO_WINDOW | windows.CREATE_NEW_PROCESS_GROUP)
	accessDenied := &os.PathError{Op: "fork/exec", Path: "slack.exe", Err: windows.ERROR_ACCESS_DENIED}
	fileNotFound := &os.PathError{Op: "fork/exec", Path: "slack.exe", Err: windows.ERROR_FILE_NOT_FOUND}
	tests := map[string]struct {
		startErrs     []error
		expectedFlags []uint32
		expectedErr   error
	}{
		"breaks away from the job of the terminal": {
			startErrs:     []error{nil},
			expectedFlags: []uint32{breakawayFlags},
		},
		"starts within a job that does not allow breaking away": {
			startErrs:     []error{accessDenied, nil},
			expectedFlags: []uint32{breakawayFlags, withinJobFlags},
		},
		"returns other errors without starting again": {
			startErrs:     []error{fileNotFound},
			expectedFlags: []uint32{breakawayFlags},
			expectedErr:   fileNotFound,
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			originalStartCommandFunc := startCommandFunc
			t.Cleanup(func() {
				startCommandFunc = originalStartCommandFunc
			})
			var started []*exec.Cmd
			startCommandFunc = func(command *exec.Cmd) error {
				err := tc.startErrs[len(started)]
				started = append(started, command)
				if err == nil {
					command.Process = &os.Process{Pid: len(started)}
				}
				return err
			}

			process, err := startDetached(func() *exec.Cmd {
				return exec.Command("slack.exe")
			})

			require.Len(t, started, len(tc.expectedFlags))
			for i, command := range started {
				assert.Equal(t, tc.expectedFlags[i], command.SysProcAttr.CreationFlags)
			}
			if len(started) == 2 {
				assert.NotSame(t, started[0], started[1], "each attempt starts a new command")
			}
			if tc.expectedErr != nil {
				assert.ErrorIs(t, err, tc.expectedErr)
				assert.Nil(t, process)
				return
			}
			require.NoError(t, err)
			assert.Same(t, started[len(started)-1].Process, process)
		})
	}
}
