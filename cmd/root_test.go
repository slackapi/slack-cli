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

package cmd

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/slackapi/slack-cli/internal/app"
	"github.com/slackapi/slack-cli/internal/config"
	"github.com/slackapi/slack-cli/internal/iostreams"
	"github.com/slackapi/slack-cli/internal/prompts"
	"github.com/slackapi/slack-cli/internal/shared"
	"github.com/slackapi/slack-cli/internal/slackcontext"
	"github.com/slackapi/slack-cli/internal/slackdeps"
	"github.com/slackapi/slack-cli/internal/slackerror"
	"github.com/slackapi/slack-cli/internal/tracer"
	"github.com/slackapi/slack-cli/test/testutil"
	"github.com/spf13/afero"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestRootCommand(t *testing.T) {
	ctx := slackcontext.MockContext(t.Context())

	tmp, _ := os.MkdirTemp("", "")
	_ = os.Chdir(tmp)
	defer os.RemoveAll(tmp)

	// Get command
	cmd, _ := Init(ctx)

	// Create mocks
	clientsMock := shared.NewClientsMock()
	testutil.MockCmdIO(clientsMock.IO, cmd)

	err := cmd.ExecuteContext(ctx)
	if err != nil {
		assert.Fail(t, "cmd.Execute had unexpected error")
	}
	output := clientsMock.GetCombinedOutput()

	for _, topLevelCommand := range cmd.Commands() {
		// In our template, we don't print out the parent command's description if it has subcommands
		// Hence, in the case where there are subcommands, we should always rather be checking
		// for the child command's description in the printout.
		if topLevelCommand.HasSubCommands() {
			for _, subCommand := range topLevelCommand.Commands() {
				// We should also ensure that we are not showing a subcommand if the parent is supposed to be hidden.
				if subCommand.Hidden || subCommand.Parent().Hidden {
					// Since this subcommand is to be hidden, we should not be relying on the Name() of the command not being present.
					// Reason: one command name could be a substring of another.  A command's `Short` value is a more reliable value to check.
					assert.NotContains(t, output, subCommand.Short, fmt.Sprintf("should contain %s in help output", subCommand.Short))
				} else {
					assert.Contains(t, output, subCommand.Short, fmt.Sprintf("should contain %s in help output", subCommand.Short))
					assert.Contains(t, output, subCommand.Name(), fmt.Sprintf("should contain %s in help output", subCommand.Name()))
				}
			}
		} else {
			// Since the command does not have child commands, we should check for the top-level command's description instead
			if topLevelCommand.Hidden {
				assert.NotContains(t, output, topLevelCommand.Short, fmt.Sprintf("should contain %s in help output", topLevelCommand.Short))
			} else {
				assert.Contains(t, output, topLevelCommand.Name(), fmt.Sprintf("should contain %s in help output", topLevelCommand.Name()))
				assert.Contains(t, output, topLevelCommand.Short, fmt.Sprintf("should contain %s in help output", topLevelCommand.Short))
			}
		}
	}
}

func Test_cleanup(t *testing.T) {
	ctx := slackcontext.MockContext(t.Context())
	clientsMock := shared.NewClientsMock()
	clientsMock.AddDefaultMocks()
	entered := make(chan struct{}, 2)
	release := make(chan struct{})
	appClientMock := &app.AppClientMock{}
	appClientMock.On("CleanUp").Run(func(mock.Arguments) {
		entered <- struct{}{}
		<-release
	}).Return()
	clientsMock.AppClient.AppClientInterface = appClientMock
	clients := shared.NewClientFactory(clientsMock.MockClientFactory(), func(clients *shared.ClientFactory) {
		clients.SDKConfig.WorkingDirectory = slackdeps.MockWorkingDirectory
	})

	var wg sync.WaitGroup
	wg.Go(func() {
		cleanup(ctx, clients)
	})
	<-entered
	wg.Go(func() {
		cleanup(ctx, clients)
	})
	select {
	case <-entered:
		t.Fatal("a second cleanup started before the first one finished")
	case <-time.After(100 * time.Millisecond):
	}
	close(release)
	wg.Wait()

	appClientMock.AssertNumberOfCalls(t, "CleanUp", 2)
}

func Test_cleanupAndExit(t *testing.T) {
	ctx := slackcontext.MockContext(t.Context())
	clientsMock := shared.NewClientsMock()
	var clients *shared.ClientFactory
	lockedAtFlush := false
	tracer.SetFlush(func() {
		lockedAtFlush = !clients.RootCleanupMutex.TryLock()
		if !lockedAtFlush {
			clients.RootCleanupMutex.Unlock()
		}
	})
	t.Cleanup(func() { tracer.SetFlush(nil) })
	lockedAtExit := false
	clientsMock.Os.On("Exit", int(iostreams.ExitCancel)).Run(func(mock.Arguments) {
		lockedAtExit = !clients.RootCleanupMutex.TryLock()
	}).Return()
	clientsMock.EventTracker.On("FlushToLogstash", mock.Anything, mock.Anything, mock.Anything, iostreams.ExitCancel).Return(nil)
	clientsMock.AddDefaultMocks()
	appClientMock := &app.AppClientMock{}
	appClientMock.On("CleanUp").Return()
	clientsMock.AppClient.AppClientInterface = appClientMock
	clients = shared.NewClientFactory(clientsMock.MockClientFactory(), func(clients *shared.ClientFactory) {
		clients.SDKConfig.WorkingDirectory = slackdeps.MockWorkingDirectory
	})

	cleanupAndExit(ctx, clients)

	appClientMock.AssertNumberOfCalls(t, "CleanUp", 1)
	clientsMock.Os.AssertCalled(t, "Exit", int(iostreams.ExitCancel))
	assert.True(t, lockedAtFlush, "a cleanup could start while the traces flushed")
	assert.True(t, lockedAtExit, "a cleanup could start before the process exited")
	assert.Equal(t, iostreams.ExitCancel, clients.IO.GetExitCode())
}

func TestExecuteContext(t *testing.T) {
	tests := map[string]struct {
		mockErr           error
		mockRuntime       string
		expectedExitCode  iostreams.ExitCode
		expectedOutputs   []string
		unexpectedOutputs []string
	}{
		"Command successfully executes": {
			mockErr:          nil,
			expectedExitCode: iostreams.ExitOK,
		},
		"Command fails execution and returns an error": {
			mockErr:          fmt.Errorf("command failed"),
			expectedExitCode: iostreams.ExitError,
			expectedOutputs: []string{
				"command failed",
			},
		},
		"Command fails execution with a missing hook and missing runtime": {
			mockErr:          slackerror.New(slackerror.ErrSDKHookNotFound),
			expectedExitCode: iostreams.ExitError,
			expectedOutputs: []string{
				slackerror.New(slackerror.ErrRuntimeNotFound).
					WithRootCause(slackerror.New(slackerror.ErrSDKHookNotFound).WithRemediation("")).
					Error(),
			},
		},
		"Command fails execution with a missing hook and existing runtime": {
			mockErr:          slackerror.New(slackerror.ErrSDKHookNotFound),
			mockRuntime:      "sh",
			expectedExitCode: iostreams.ExitError,
			expectedOutputs: []string{
				slackerror.New(slackerror.ErrSDKHookNotFound).Error(),
			},
			unexpectedOutputs: []string{
				slackerror.ErrRuntimeNotFound,
			},
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := slackcontext.MockContext(t.Context())

			// Mock clients
			clientsMock := shared.NewClientsMock()
			clientsMock.AddDefaultMocks()
			clientsMock.EventTracker.On("FlushToLogstash", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil)
			clients := shared.NewClientFactory(clientsMock.MockClientFactory(), func(clients *shared.ClientFactory) {
				clients.SDKConfig.Runtime = tc.mockRuntime
			})

			// Mock command
			cmd := &cobra.Command{
				Use: "mock [flags]",
				RunE: func(cmd *cobra.Command, args []string) error {
					return tc.mockErr
				},
			}
			testutil.MockCmdIO(clientsMock.IO, cmd)

			// Execute the command
			ExecuteContext(ctx, cmd, clients)
			output := clientsMock.GetCombinedOutput()

			// Assertions
			require.Equal(t, tc.expectedExitCode, clients.IO.GetExitCode())
			clientsMock.EventTracker.AssertCalled(t, "FlushToLogstash", mock.Anything, mock.Anything, mock.Anything, tc.expectedExitCode)

			for _, expectedOutput := range tc.expectedOutputs {
				require.Contains(t, output, expectedOutput)
			}
			for _, unexpectedOutputs := range tc.unexpectedOutputs {
				require.NotContains(t, output, unexpectedOutputs)
			}
		})
	}
}

func Test_Init(t *testing.T) {
	ctx := slackcontext.MockContext(t.Context())
	_, clients := Init(ctx)
	assert.IsType(t, &prompts.Client{}, clients.Prompts)
}

func Test_InitConfig(t *testing.T) {
	tests := map[string]struct {
		tokenFlag              string
		stdin                  string
		stdinTTY               bool
		getwdErr               error
		configDirFlag          string
		accessibleFlag         bool
		projectID              string
		expectedToken          string
		expectedTokenFromStdin bool
		expectedExecutionDir   string
		expectedConfigDir      string
		expectedNoColor        bool
		expectedProjectID      string
		expectedError          string
	}{
		"falls back to the current directory when the working directory is unknown": {
			getwdErr:             errors.New("getwd failed"),
			expectedExecutionDir: ".",
		},
		"uses a custom config directory passed with the flag": {
			configDirFlag:     "/tmp/custom-config",
			expectedConfigDir: "/tmp/custom-config",
		},
		"turns off color in accessible mode": {
			accessibleFlag:  true,
			expectedNoColor: true,
		},
		"reads the project ID when run in a project": {
			projectID:         "00000000-0000-0000-0000-000000000000",
			expectedProjectID: "00000000-0000-0000-0000-000000000000",
		},
		"keeps a token passed with the flag": {
			tokenFlag:     "xoxp-example",
			expectedToken: "xoxp-example",
		},
		"reads the token from standard input": {
			tokenFlag:              "-",
			stdin:                  "xoxp-example\n",
			expectedToken:          "xoxp-example",
			expectedTokenFromStdin: true,
		},
		"errors when the token is read from a terminal": {
			tokenFlag:     "-",
			stdinTTY:      true,
			expectedError: slackerror.ErrMissingInput,
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := slackcontext.MockContext(t.Context())
			clientsMock := shared.NewClientsMock()
			clientsMock.IO.On("IsStdinTTY").Return(tc.stdinTTY)
			clientsMock.IO.Stdin = bytes.NewBufferString(tc.stdin)
			clientsMock.Auth.On("ResolveAPIHost", mock.Anything, mock.Anything, mock.Anything).Return("https://slack.com")
			clientsMock.Auth.On("ResolveLogstashHost", mock.Anything, mock.Anything).Return("https://slackb.com")
			clientsMock.Auth.On("MapAuthTokensToDomains", mock.Anything).Return("")
			if tc.getwdErr != nil {
				clientsMock.Os.On("Getwd").Return("", tc.getwdErr)
			}
			clientsMock.AddDefaultMocks()
			if tc.configDirFlag != "" {
				require.NoError(t, clientsMock.Fs.MkdirAll(tc.configDirFlag, 0o755))
			}
			if tc.projectID != "" {
				require.NoError(t, clientsMock.Fs.MkdirAll(filepath.Join(slackdeps.MockWorkingDirectory, ".slack"), 0o755))
				require.NoError(t, afero.WriteFile(clientsMock.Fs, config.GetProjectHooksJSONFilePath(slackdeps.MockWorkingDirectory), []byte("{}"), 0o644))
				require.NoError(t, afero.WriteFile(clientsMock.Fs, config.GetProjectConfigJSONFilePath(slackdeps.MockWorkingDirectory), []byte(`{"project_id":"`+tc.projectID+`"}`), 0o644))
			}
			clients := shared.NewClientFactory(clientsMock.MockClientFactory())
			clients.Config.TokenFlag = tc.tokenFlag
			clients.Config.ConfigDirFlag = tc.configDirFlag
			clients.Config.AccessibleFlag = tc.accessibleFlag

			err := InitConfig(ctx, clients, &cobra.Command{})
			if tc.expectedError != "" {
				require.Error(t, err)
				assert.Equal(t, tc.expectedError, slackerror.ToSlackError(err).Code)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.expectedToken, clients.Config.TokenFlag)
			assert.Equal(t, tc.expectedTokenFromStdin, clients.Config.TokenFromStdin)
			assert.Equal(t, tc.expectedNoColor, clients.Config.NoColor)
			assert.Equal(t, tc.expectedProjectID, clients.Config.ProjectID)
			if tc.expectedExecutionDir != "" {
				clientsMock.Os.AssertCalled(t, "SetExecutionDir", tc.expectedExecutionDir)
			}
			if tc.expectedConfigDir != "" {
				configDir, err := clients.Config.SystemConfig.SlackConfigDir(ctx)
				require.NoError(t, err)
				assert.Equal(t, tc.expectedConfigDir, configDir)
			}
		})
	}
}

func TestVersionFlags(t *testing.T) {
	ctx := slackcontext.MockContext(t.Context())

	tmp, _ := os.MkdirTemp("", "")
	_ = os.Chdir(tmp)
	defer os.RemoveAll(tmp)

	var output string

	// Get command
	cmd, _ := Init(ctx)

	// Create mocks
	clientsMock := shared.NewClientsMock()
	testutil.MockCmdIO(clientsMock.IO, cmd)

	// Test --version
	cmd.SetArgs([]string{"--version"})
	err := cmd.ExecuteContext(ctx)
	if err != nil {
		assert.Fail(t, "cmd.Execute had unexpected error", err.Error())
	}
	output = clientsMock.GetCombinedOutput()
	assert.True(t, testutil.ContainsSemVer(output), `--version should output the version number but yielded "%s"`, output)

	// Test -v
	cmd.SetArgs([]string{"-v"})
	err2 := cmd.ExecuteContext(ctx)
	if err2 != nil {
		assert.Fail(t, "cmd.Execute had unexpected error", err.Error())
	}
	output = clientsMock.GetCombinedOutput()
	assert.True(t, testutil.ContainsSemVer(output), `-v should output the version number but yielded "%s"`, output)
}

func Test_NewSuggestion(t *testing.T) {
	ctx := slackcontext.MockContext(t.Context())

	tmp, _ := os.MkdirTemp("", "")
	_ = os.Chdir(tmp)
	defer os.RemoveAll(tmp)

	// Get command
	cmd, clients := Init(ctx)

	// Create mocks
	clientsMock := shared.NewClientsMock()
	clients.IO = clientsMock.IO
	testutil.MockCmdIO(clientsMock.IO, cmd)

	// Execute new command
	cmd.SetArgs([]string{"new"})
	err := cmd.ExecuteContext(ctx)

	require.Error(t, err, "should have error because command not found")
	require.Regexp(t, `Did you mean this\?\s+create`, err.Error(), "should suggest the create command")
}

func Test_SkillFlag(t *testing.T) {
	ctx := slackcontext.MockContext(t.Context())
	cmd, clients := Init(ctx)
	clientsMock := shared.NewClientsMock()
	clients.IO = clientsMock.IO

	// Call RunE directly since executing the command runs the global initializers of other tests
	cmd.SetContext(ctx)
	require.NoError(t, cmd.ParseFlags([]string{"--skill"}))
	err := cmd.RunE(cmd, []string{})
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(clientsMock.GetStdoutOutput(), "---\nname: slack-cli\n"))
}

func Test_Aliases(t *testing.T) {
	ctx := slackcontext.MockContext(t.Context())

	tmp, _ := os.MkdirTemp("", "")
	_ = os.Chdir(tmp)
	defer os.RemoveAll(tmp)

	Init(ctx)

	tests := map[string]struct {
		args     string
		expected string
	}{
		"List alias": {
			args:     "list --help",
			expected: "auth list",
		},
		"Login alias": {
			args:     "login --help",
			expected: "auth login",
		},
		"Logout alias": {
			args:     "logout --help",
			expected: "auth logout",
		},
		"Activity alias": {
			args:     "activity --help",
			expected: "platform activity",
		},
		"Deploy alias": {
			args:     "deploy --help",
			expected: "platform deploy",
		},
		"Run alias": {
			args:     "run --help",
			expected: "platform run",
		},
		"Install alias": {
			args:     "install --help",
			expected: "app install",
		},
		"Uninstall alias": {
			args:     "uninstall --help",
			expected: "app uninstall",
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			output, err := testExecCmd(ctx, strings.Fields(tc.args))
			require.NoError(t, err)
			require.Contains(t, output, tc.expected)
		})
	}
}

// testExecCmd will execute the root cobra command with args and return the output
func testExecCmd(ctx context.Context, args []string) (string, error) {
	// Get command
	cmd, clients := Init(ctx)

	// Create mocks
	clientsMock := shared.NewClientsMock()
	clientsMock.AddDefaultMocks()
	clients.IO = clientsMock.IO
	testutil.MockCmdIO(clientsMock.IO, cmd)

	cmd.SetArgs(args)
	err := cmd.ExecuteContext(ctx)
	if err != nil {
		return "", err
	}
	return clientsMock.GetCombinedOutput(), nil
}

func Test_CommandDescriptionsRenderForDocs(t *testing.T) {
	ctx := slackcontext.MockContext(t.Context())
	tmp, _ := os.MkdirTemp("", "")
	_ = os.Chdir(tmp)
	defer os.RemoveAll(tmp)

	cmd, _ := Init(ctx)

	// Matches a lone { that is not escaped (\{) and not part of a Go template ({{)
	unescapedBrace := regexp.MustCompile(`[^\\{]\{[^{]`)

	var walk func(*cobra.Command)
	walk = func(c *cobra.Command) {
		if c.Long != "" {
			t.Run(c.CommandPath(), func(t *testing.T) {
				assert.NotRegexp(t, unescapedBrace, c.Long,
					"description contains unescaped '{' which breaks the MDX docs site; escape as \\{")
			})
		}
		for _, child := range c.Commands() {
			walk(child)
		}
	}
	walk(cmd)
}
