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

package app

import (
	"testing"

	"github.com/slackapi/slack-cli/internal/api"
	"github.com/slackapi/slack-cli/internal/config"
	"github.com/slackapi/slack-cli/internal/hooks"
	"github.com/slackapi/slack-cli/internal/shared/types"
	"github.com/slackapi/slack-cli/internal/slackcontext"
	"github.com/slackapi/slack-cli/internal/slackdeps"
	"github.com/slackapi/slack-cli/internal/slackerror"
	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func Test_AppManifest_SetManifestEnvTeamVars(t *testing.T) {
	tests := map[string]struct {
		teamDomain string
		isDev      bool
		manifest   map[string]string
		expected   map[string]string
	}{
		"workspace and prod environment is set": {
			teamDomain: "bigspeck",
			isDev:      false,
			manifest:   nil,
			expected: map[string]string{
				"SLACK_WORKSPACE": "bigspeck",
				"SLACK_ENV":       "deployed",
			},
		},
		"workspace and local environment is set": {
			teamDomain: "sandbox",
			isDev:      true,
			manifest:   map[string]string{"SLACK_APP_ID": "A1234"},
			expected: map[string]string{
				"SLACK_APP_ID":    "A1234",
				"SLACK_WORKSPACE": "sandbox",
				"SLACK_ENV":       "local",
			},
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			teamManifest := SetManifestEnvTeamVars(tc.manifest, tc.teamDomain, tc.isDev)
			require.Equal(t, len(tc.expected), len(teamManifest))
			for key, val := range tc.expected {
				require.Equal(t, val, teamManifest[key])
			}
		})
	}
}

func Test_AppManifest_GetManifestLocal(t *testing.T) {
	sourceFlagRemediation := "The \"get-manifest\" hook in \"" + config.GetProjectHooksJSONFilePath() + "\" is run with a --source flag appended\nRemove the hook to read \"manifest.json\" from the project root"
	tests := map[string]struct {
		hookCommand         string
		hookOutput          string
		hookErr             error
		manifestFile        string
		expectedManifest    types.SlackYaml
		expectedErrCode     string
		expectedRemediation string
		expectHookCall      bool
	}{
		"prefers hook over manifest.json when hook is available": {
			hookCommand:  "echo manifest",
			hookOutput:   `{"display_information":{"name":"hook-app"}}`,
			manifestFile: `{"display_information":{"name":"file-app"}}`,
			expectedManifest: types.SlackYaml{
				AppManifest: types.AppManifest{
					DisplayInformation: types.DisplayInformation{Name: "hook-app"},
				},
			},
			expectHookCall: true,
		},
		"falls back to manifest.json when no hook exists": {
			manifestFile: `{"display_information":{"name":"file-app"}}`,
			expectedManifest: types.SlackYaml{
				AppManifest: types.AppManifest{
					DisplayInformation: types.DisplayInformation{Name: "file-app"},
				},
			},
		},
		"errors if no hook and no manifest.json": {
			expectedErrCode: slackerror.ErrNoFile,
		},
		"errors if manifest.json contains invalid JSON": {
			manifestFile:    `not json`,
			expectedErrCode: slackerror.ErrInvalidManifest,
		},
		"returns manifest from hook output": {
			hookCommand: "generate-manifest",
			hookOutput:  `{"display_information":{"name":"hook-app"}}`,
			expectedManifest: types.SlackYaml{
				AppManifest: types.AppManifest{
					DisplayInformation: types.DisplayInformation{Name: "hook-app"},
				},
			},
			expectHookCall: true,
		},
		"parses hook output with leading characters": {
			hookCommand: "generate-manifest",
			hookOutput:  `...{"display_information":{"name":"hook-app"}}`,
			expectedManifest: types.SlackYaml{
				AppManifest: types.AppManifest{
					DisplayInformation: types.DisplayInformation{Name: "hook-app"},
				},
			},
			expectHookCall: true,
		},
		"errors if hook execution errors": {
			hookCommand:     "generate-manifest",
			hookOutput:      `{}`,
			hookErr:         slackerror.New(slackerror.ErrNoFile),
			expectedErrCode: slackerror.ErrInvalidManifest,
			expectHookCall:  true,
		},
		"errors with a suggestion if the hook rejects the source flag": {
			hookCommand: "cat manifest.json",
			hookErr: slackerror.New(slackerror.ErrSDKHookInvocationFailed).
				WithDetails(slackerror.ErrorDetails{{Message: "cat: --source=/project: No such file or directory"}}),
			manifestFile:        `{"display_information":{"name":"file-app"}}`,
			expectedErrCode:     slackerror.ErrInvalidManifest,
			expectedRemediation: sourceFlagRemediation,
			expectHookCall:      true,
		},
		"errors with a suggestion if the hook rejects each of the message boundaries flags": {
			hookCommand: "cat manifest.json",
			hookErr: slackerror.New(slackerror.ErrSDKHookInvocationFailed).
				WithDetails(slackerror.ErrorDetails{{Message: "cat: --source=/project: No such file or directory\ncat: --protocol=message-boundaries: No such file or directory\ncat: --boundary=abc123: No such file or directory"}}),
			expectedErrCode:     slackerror.ErrInvalidManifest,
			expectedRemediation: sourceFlagRemediation,
			expectHookCall:      true,
		},
		"errors without a suggestion if the hook prints its arguments": {
			hookCommand: "deno run get_manifest.ts",
			hookErr: slackerror.New(slackerror.ErrSDKHookInvocationFailed).
				WithDetails(slackerror.ErrorDetails{{Message: "Deno has panicked. This is a bug in Deno.\nArgs: [\"deno\", \"run\", \"get_manifest.ts\", \"--source=/project\", \"--protocol=message-boundaries\", \"--boundary=abc123\"]"}}),
			expectedErrCode: slackerror.ErrInvalidManifest,
			expectHookCall:  true,
		},
		"errors without a suggestion if the hook rejects every message boundaries flag on one line": {
			hookCommand: "python3 get_manifest.py",
			hookErr: slackerror.New(slackerror.ErrSDKHookInvocationFailed).
				WithDetails(slackerror.ErrorDetails{{Message: "usage: get_manifest.py [-h]\nget_manifest.py: error: unrecognized arguments: --source=/project --protocol=message-boundaries --boundary=abc123"}}),
			expectedErrCode: slackerror.ErrInvalidManifest,
			expectHookCall:  true,
		},
		"errors without a suggestion if only npm warns about the source flag": {
			hookCommand: "npm run manifest",
			hookErr: slackerror.New(slackerror.ErrSDKHookInvocationFailed).
				WithDetails(slackerror.ErrorDetails{{Message: "npm warn Unknown cli config \"--source\". This will stop working in the next major version of npm.\nError: Cannot find module './manifest'"}}),
			expectedErrCode: slackerror.ErrInvalidManifest,
			expectHookCall:  true,
		},
		"errors without a suggestion if npm warns in caps about the source flag": {
			hookCommand: "npm run manifest",
			hookErr: slackerror.New(slackerror.ErrSDKHookInvocationFailed).
				WithDetails(slackerror.ErrorDetails{{Message: "npm WARN Unknown cli config \"--source\". This will stop working in the next major version of npm.\nError: Cannot find module './manifest'"}}),
			expectedErrCode: slackerror.ErrInvalidManifest,
			expectHookCall:  true,
		},
		"errors if hook output has no JSON": {
			hookCommand:     "generate-manifest",
			hookOutput:      `...unknown`,
			expectedErrCode: slackerror.ErrInvalidManifest,
			expectHookCall:  true,
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := slackcontext.MockContext(t.Context())
			fsMock := slackdeps.NewFsMock()
			osMock := slackdeps.NewOsMock()
			osMock.AddDefaultMocks()
			configMock := config.NewConfig(fsMock, osMock)
			configMock.DomainAuthTokens = "api.slack.com"
			mockSDKConfig := hooks.NewSDKConfigMock()
			mockSDKConfig.WorkingDirectory = "/project"

			if tc.hookCommand != "" {
				mockSDKConfig.Hooks.GetManifest = hooks.HookScript{Name: "GetManifest", Command: tc.hookCommand}
			} else {
				mockSDKConfig.Hooks.GetManifest = hooks.HookScript{Name: "GetManifest"}
			}

			if tc.manifestFile != "" {
				_ = fsMock.MkdirAll("/project", 0755)
				_ = afero.WriteFile(fsMock, "/project/manifest.json", []byte(tc.manifestFile), 0644)
			}

			mockHookExecutor := &hooks.MockHookExecutor{}
			if tc.hookCommand != "" {
				mockHookExecutor.On("Execute", mock.Anything, mock.Anything).
					Return(tc.hookOutput, tc.hookErr)
			}

			manifestClient := NewManifestClient(&api.APIMock{}, configMock, fsMock)
			result, err := manifestClient.GetManifestLocal(ctx, mockSDKConfig, mockHookExecutor)

			if tc.expectedErrCode != "" {
				require.Error(t, err)
				assert.Equal(t, tc.expectedErrCode, err.(*slackerror.Error).Code)
				assert.Equal(t, tc.expectedRemediation, err.(*slackerror.Error).Remediation)
			} else {
				require.NoError(t, err)
				assert.Equal(t, tc.expectedManifest, result)
			}

			if tc.expectHookCall {
				mockHookExecutor.AssertCalled(t, "Execute", mock.Anything, mock.Anything)
			} else {
				mockHookExecutor.AssertNotCalled(t, "Execute", mock.Anything, mock.Anything)
			}
		})
	}
}

func Test_AppManifest_GetManifestRemote(t *testing.T) {
	tests := map[string]struct {
		mockAppID            string
		mockToken            string
		mockManifestResponse types.SlackYaml
		mockManifestError    error
		expectedManifest     types.SlackYaml
		expectedError        error
	}{
		"returns the manifest from a successful api response": {
			mockAppID: "A0123",
			mockToken: "xoxb-example",
			mockManifestResponse: types.SlackYaml{
				AppManifest: types.AppManifest{
					DisplayInformation: types.DisplayInformation{
						Name: "slackbot",
					}},
			},
			expectedManifest: types.SlackYaml{
				AppManifest: types.AppManifest{
					DisplayInformation: types.DisplayInformation{
						Name: "slackbot",
					}},
			},
		},
		"errors if the api response returns an error": {
			mockAppID:         "A0123",
			mockToken:         "xoxb-broken",
			mockManifestError: slackerror.New(slackerror.ErrAppManifestAccess),
			expectedError:     slackerror.New(slackerror.ErrAppManifestAccess),
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := slackcontext.MockContext(t.Context())
			fsMock := slackdeps.NewFsMock()
			osMock := slackdeps.NewOsMock()
			osMock.AddDefaultMocks()
			configMock := config.NewConfig(fsMock, osMock)
			apic := &api.APIMock{}
			apic.On("ExportAppManifest", mock.Anything, mock.Anything, mock.Anything).
				Return(api.ExportAppResult{Manifest: tc.mockManifestResponse}, tc.mockManifestError)
			manifestClient := NewManifestClient(apic, configMock, fsMock)

			manifest, err := manifestClient.GetManifestRemote(ctx, tc.mockToken, tc.mockAppID)
			if tc.expectedError != nil {
				assert.Equal(t, tc.expectedError, err)
			} else {
				assert.NoError(t, err)
				assert.Equal(t, tc.expectedManifest, manifest)
				apic.AssertCalled(t, "ExportAppManifest", mock.Anything, tc.mockToken, tc.mockAppID)
			}
		})
	}
}
