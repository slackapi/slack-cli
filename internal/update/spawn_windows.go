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
	"errors"
	"os"
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

// detachedCreationFlags start the command with a hidden console of its own and in a new process
// group so it keeps running after the console closes and doesn't receive its interrupts. A hidden
// console is used instead of none so the commands it runs don't each open a console window.
const detachedCreationFlags = windows.CREATE_NO_WINDOW | windows.CREATE_NEW_PROCESS_GROUP

var startCommandFunc = (*exec.Cmd).Start

// startDetached starts the command from newCommand detached from the console and outside the job
// of the terminal, so a job that kills its processes when the terminal closes doesn't stop an
// update mid-install. A job that doesn't allow breaking away denies access, and the command then
// starts again within the job, from a new command since a command can only start once.
func startDetached(newCommand func() *exec.Cmd) (*os.Process, error) {
	process, err := startWithCreationFlags(newCommand(), detachedCreationFlags|windows.CREATE_BREAKAWAY_FROM_JOB)
	if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		return startWithCreationFlags(newCommand(), detachedCreationFlags)
	}
	return process, err
}

func startWithCreationFlags(command *exec.Cmd, creationFlags uint32) (*os.Process, error) {
	command.SysProcAttr = &syscall.SysProcAttr{CreationFlags: creationFlags}
	if err := startCommandFunc(command); err != nil {
		return nil, err
	}
	return command.Process, nil
}
