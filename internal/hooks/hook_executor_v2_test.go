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

package hooks

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/slackapi/slack-cli/internal/config"
	"github.com/slackapi/slack-cli/internal/iostreams"
	"github.com/slackapi/slack-cli/internal/slackcontext"
	"github.com/slackapi/slack-cli/internal/slackdeps"
	"github.com/slackapi/slack-cli/internal/slackerror"
	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var mockBoundaryString = "boundary-string"
var sixtyFourKBString = string(make([]byte, (64*1024)+1))
var fiveHundredTwelveKBString = string(make([]byte, (512*1024)+1))

// mockBoundaryStringGenerator returns a random string for finding in tests
func mockBoundaryStringGenerator() string {
	return mockBoundaryString
}

func Test_Hook_Execute_V2_Protocol(t *testing.T) {
	tests := map[string]struct {
		opts  HookExecOpts
		setup func(afero.Fs)
		check func(*testing.T, string, error, ExecInterface)
	}{
		"error if hook command unavailable": {
			opts: HookExecOpts{
				Hook: HookScript{Name: "batman"},
			},
			check: func(t *testing.T, response string, err error, mockExec ExecInterface) {
				require.Equal(t, slackerror.New(slackerror.ErrSDKHookNotFound).WithMessage("The command for 'batman' was not found"), err)
			},
		},
		"local tools return ordinary output without protocol flags": {
			opts: HookExecOpts{
				SkipSDKProtocol: true,
				Hook:            HookScript{Name: "InstallProjectDependencies", Command: "pnpm install"},
				Exec:            &MockExec{mockCommand: &MockCommand{MockStdout: []byte("Done")}},
			},
			check: func(t *testing.T, response string, err error, mockExec ExecInterface) {
				require.NoError(t, err)
				require.Equal(t, "Done", response)
				require.Equal(t, []string{"pnpm", "install"}, mockExec.(*MockExec).mockCommand.CommandArgs)
			},
		},
		"successful execution": {
			opts: HookExecOpts{
				Hook: HookScript{Name: "happypath", Command: "echo {}"},
				Env: map[string]string{
					"BATMAN": "robin",
					"WHOAMI": "lumpy space princess",
					"YIN":    "yang",
				},
				Exec: &MockExec{
					mockCommand: &MockCommand{
						MockStdout: []byte(mockBoundaryString + `{"message": "hello world"}` + mockBoundaryString),
						Err:        nil,
					},
				},
			},
			check: func(t *testing.T, response string, err error, mockExec ExecInterface) {
				require.Equal(t, `{"message": "hello world"}`, response)
				require.Equal(t, nil, err)
				require.Contains(t, mockExec.(*MockExec).mockCommand.Env, `BATMAN=robin`)
				require.Contains(t, mockExec.(*MockExec).mockCommand.Env, `WHOAMI=lumpy space princess`)
				require.Contains(t, mockExec.(*MockExec).mockCommand.Env, `YIN=yang`)
			},
		},
		"successful execution with payload > 64kb": {
			opts: HookExecOpts{
				Hook: HookScript{Name: "happypath", Command: "echo {}"},
				Env: map[string]string{
					"BATMAN": "robin",
					"YIN":    "yang",
				},
				Exec: &MockExec{
					mockCommand: &MockCommand{
						StdoutIO: io.NopCloser(strings.NewReader(mockBoundaryString + sixtyFourKBString + mockBoundaryString)),
						Err:      nil,
					},
				},
			},
			check: func(t *testing.T, response string, err error, mockExec ExecInterface) {
				require.Equal(t, sixtyFourKBString, response)
				require.Equal(t, nil, err)
				require.Contains(t, mockExec.(*MockExec).mockCommand.Env, `BATMAN=robin`)
				require.Contains(t, mockExec.(*MockExec).mockCommand.Env, `YIN=yang`)
			},
		},
		"successful execution with payload > 512kb": {
			opts: HookExecOpts{
				Hook: HookScript{Name: "happypath", Command: "echo {}"},
				Exec: &MockExec{
					mockCommand: &MockCommand{
						StdoutIO: io.NopCloser(strings.NewReader("before" + mockBoundaryString + fiveHundredTwelveKBString + mockBoundaryString + "after")),
						Err:      nil,
					},
				},
			},
			check: func(t *testing.T, response string, err error, mockExec ExecInterface) {
				require.NoError(t, err)
				require.Equal(t, fiveHundredTwelveKBString, response)
			},
		},
		"failed command execution": {
			opts: HookExecOpts{
				Hook: HookScript{Command: "boom", Name: "sadpath"},
				Exec: &MockExec{
					mockCommand: &MockCommand{
						Err:        errors.New("explosion"),
						MockStderr: []byte("fireworks for the skies above"),
					},
				},
			},
			check: func(t *testing.T, response string, err error, mockExec ExecInterface) {
				require.Equal(t, slackerror.New(slackerror.ErrSDKHookInvocationFailed).
					WithMessage("Error running 'sadpath' command: explosion").
					WithDetails(slackerror.ErrorDetails{
						slackerror.ErrorDetail{
							Message: "fireworks for the skies above",
						},
					}),
					err,
				)
			},
		},
		"dotenv vars and hook vars are loaded into the environment": {
			opts: HookExecOpts{
				Hook: HookScript{Name: "happypath", Command: "echo {}"},
				Env: map[string]string{
					"OPTS_VAR": "from_opts",
				},
				Exec: &MockExec{
					mockCommand: &MockCommand{
						MockStdout: []byte(mockBoundaryString + `{"ok": true}` + mockBoundaryString),
						Err:        nil,
					},
				},
			},
			setup: func(fs afero.Fs) {
				_ = afero.WriteFile(fs, ".env", []byte("DOTENV_VAR=from_dotenv\n"), 0600)
			},
			check: func(t *testing.T, response string, err error, mockExec ExecInterface) {
				require.NoError(t, err)
				require.Equal(t, `{"ok": true}`, response)
				require.Contains(t, mockExec.(*MockExec).mockCommand.Env, `DOTENV_VAR=from_dotenv`)
				require.Contains(t, mockExec.(*MockExec).mockCommand.Env, `OPTS_VAR=from_opts`)
			},
		},
		"fail to parse payload due to improper boundary strings": {
			opts: HookExecOpts{
				Hook: HookScript{Name: "happypath", Command: "echo {}"},
				Env:  map[string]string{},
				Exec: &MockExec{
					mockCommand: &MockCommand{
						StdoutIO: io.NopCloser(strings.NewReader("diagnostic info" + mockBoundaryString + mockBoundaryString + `{"message": "hello world"}` + mockBoundaryString)),
						StderrIO: io.NopCloser(strings.NewReader(``)),
						Err:      nil,
					},
				},
			},
			check: func(t *testing.T, response string, err error, mockExec ExecInterface) {
				require.Equal(t, "", response)
				require.Equal(t, nil, err)
			},
		},
		"fail to parse payload due to missing boundary strings": {
			opts: HookExecOpts{
				Hook: HookScript{Name: "happypath", Command: "echo {}"},
				Env:  map[string]string{},
				Exec: &MockExec{
					mockCommand: &MockCommand{
						MockStdout: []byte(`{"message": "hello world"}`),
						Err:        nil,
					},
				},
			},
			check: func(t *testing.T, response string, err error, mockExec ExecInterface) {
				require.Equal(t, "", response)
				require.Equal(t, nil, err)
			},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := slackcontext.MockContext(t.Context())
			generateBoundary = mockBoundaryStringGenerator
			fs := slackdeps.NewFsMock()
			os := slackdeps.NewOsMock()
			config := config.NewConfig(fs, os)
			ios := iostreams.NewIOStreamsMock(config, fs, os)
			ios.AddDefaultMocks()
			memFs := afero.NewMemMapFs()
			hookExecutor := &HookExecutorMessageBoundaryProtocol{
				IO: ios,
				Fs: memFs,
			}
			if tc.setup != nil {
				tc.setup(memFs)
			}
			response, err := hookExecutor.Execute(ctx, tc.opts)
			tc.check(t, response, err, tc.opts.Exec)
		})
	}
}

func Test_Hook_Execute_V2_GenerateRandomBoundary(t *testing.T) {
	randomString1 := generateRandomBoundary()
	randomString2 := generateRandomBoundary()

	assert.NotEqual(t, randomString1, randomString2)
	assert.Equal(t, 64, len(randomString1))
	assert.Equal(t, 64, len(randomString2))
}

func Test_Hook_Execute_V2_GenerateRandomBoundary_UsesSHA256(t *testing.T) {
	boundary := generateRandomBoundary()
	_, err := hex.DecodeString(boundary)
	assert.NoError(t, err)
	assert.Equal(t, sha256.Size*2, len(boundary))
}
