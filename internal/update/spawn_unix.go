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

//go:build !windows

package update

import (
	"os"
	"os/exec"
	"syscall"
)

// detach starts the command in a new session so it keeps running after the terminal closes.
func detach(command *exec.Cmd) {
	command.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}

// startDetached starts the command from newCommand detached from the terminal.
func startDetached(newCommand func() *exec.Cmd) (*os.Process, error) {
	command := newCommand()
	detach(command)
	if err := command.Start(); err != nil {
		return nil, err
	}
	return command.Process, nil
}
