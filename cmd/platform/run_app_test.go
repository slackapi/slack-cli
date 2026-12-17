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

package platform

import (
	"context"
	"os"
	"testing"

	"github.com/slackapi/slack-cli/internal/api"
	"github.com/slackapi/slack-cli/internal/app"
	"github.com/slackapi/slack-cli/internal/hooks"
	"github.com/slackapi/slack-cli/internal/shared"
	"github.com/slackapi/slack-cli/internal/shared/types"
	"github.com/slackapi/slack-cli/internal/slackcontext"
	"github.com/slackapi/slack-cli/internal/slackerror"
	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

// unreadableFs wraps a filesystem so reading the .env file errors with something other than a missing file
type unreadableFs struct{ afero.Fs }

// Open returns a permission error for every path, which slackdotenv.Read reports as a read failure
func (unreadableFs) Open(string) (afero.File, error) { return nil, os.ErrPermission }

func Test_newLocalServer(t *testing.T) {
	clients := shared.NewClientFactory()
	localHostedContext := LocalHostedContext{AppID: "A123"}
	cliConfig := hooks.SDKCLIConfig{Runtime: "node"}

	server := newLocalServer(clients, "xapp-123", localHostedContext, cliConfig, "app.js")

	expected := &LocalServer{
		clients:            clients,
		token:              "xapp-123",
		localHostedContext: localHostedContext,
		cliConfig:          cliConfig,
		appFilePath:        "app.js",
	}
	assert.Equal(t, expected, server)
}

func Test_Run(t *testing.T) {
	teamID := "T123"
	teamName := "team"
	userID := "U123"
	tests := map[string]struct {
		sessionErr     error
		startHook      hooks.HookScript
		installState   types.InstallState
		installErr     error
		showTriggers   bool
		triggersErr    error
		manifestErr    error
		dotenv         string
		dotenvReadErr  bool
		expectedState  types.InstallState
		expectedErr    string
		expectedMsg    string
		expectedOutput string
		expectInstall  bool
		expectList     bool
	}{
		"errors when the auth session is not valid": {
			sessionErr:  slackerror.New(slackerror.ErrInvalidAuth),
			expectedErr: slackerror.ErrLocalAppRun,
		},
		"errors when the project has no start hook": {
			expectedErr: slackerror.ErrSDKHookNotFound,
		},
		"errors when the local app install fails": {
			startHook:     hooks.HookScript{Name: "Start", Command: "npm start"},
			installErr:    slackerror.New(slackerror.ErrAppInstall),
			expectedErr:   slackerror.ErrLocalAppRun,
			expectInstall: true,
		},
		"returns without starting the app when the install request is pending": {
			startHook:     hooks.HookScript{Name: "Start", Command: "npm start"},
			installState:  types.InstallRequestPending,
			expectedState: types.InstallSuccess,
			expectInstall: true,
		},
		"returns without starting the app when the install request is cancelled": {
			startHook:     hooks.HookScript{Name: "Start", Command: "npm start"},
			installState:  types.InstallRequestCancelled,
			expectedState: types.InstallSuccess,
			expectInstall: true,
		},
		"returns without starting the app when the install request is not sent": {
			startHook:     hooks.HookScript{Name: "Start", Command: "npm start"},
			installState:  types.InstallRequestNotSent,
			expectedState: types.InstallSuccess,
			expectInstall: true,
		},
		"errors when generating a trigger fails": {
			startHook:     hooks.HookScript{Name: "Start", Command: "npm start"},
			installState:  types.InstallSuccess,
			showTriggers:  true,
			triggersErr:   slackerror.New(slackerror.ErrHTTPRequestFailed),
			expectedErr:   slackerror.ErrHTTPRequestFailed,
			expectInstall: true,
		},
		"errors with the trigger error after listing workflows when the workflow is not found": {
			startHook:      hooks.HookScript{Name: "Start", Command: "npm start"},
			installState:   types.InstallSuccess,
			showTriggers:   true,
			triggersErr:    slackerror.New(slackerror.ErrWorkflowNotFound),
			expectedErr:    slackerror.ErrWorkflowNotFound,
			expectedOutput: "Your app has no workflows",
			expectInstall:  true,
			expectList:     true,
		},
		"errors listing workflows when the workflow is not found and the manifest cannot be fetched": {
			startHook:     hooks.HookScript{Name: "Start", Command: "npm start"},
			installState:  types.InstallSuccess,
			showTriggers:  true,
			triggersErr:   slackerror.New(slackerror.ErrWorkflowNotFound),
			manifestErr:   slackerror.New(slackerror.ErrAppManifestAccess),
			expectedMsg:   "Error listing workflows",
			expectInstall: true,
			expectList:    true,
		},
		"errors when the local .env file cannot be read": {
			startHook:     hooks.HookScript{Name: "Start", Command: "npm start"},
			installState:  types.InstallSuccess,
			dotenvReadErr: true,
			expectedErr:   slackerror.ErrLocalAppRun,
			expectedMsg:   "Failed to read the local .env file",
			expectInstall: true,
		},
		"errors when the local .env file cannot be parsed": {
			startHook:     hooks.HookScript{Name: "Start", Command: "npm start"},
			installState:  types.InstallSuccess,
			dotenv:        `KEY="unclosed`,
			expectedErr:   slackerror.ErrLocalAppRun,
			expectInstall: true,
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := slackcontext.MockContext(t.Context())
			clientsMock := shared.NewClientsMock()
			clientsMock.API.On("ValidateSession", mock.Anything, "xoxp-123").Return(api.AuthSession{
				TeamID:   &teamID,
				TeamName: &teamName,
				UserID:   &userID,
			}, tc.sessionErr)
			clientsMock.API.On("WorkflowsTriggersList", mock.Anything, "xoxp-123", mock.Anything).Return([]types.DeployedTrigger{}, "", tc.triggersErr)
			clientsMock.AddDefaultMocks()
			manifestMock := &app.ManifestMockObject{}
			manifestMock.On("GetManifestRemote", mock.Anything, "xoxp-123", "A123").Return(types.SlackYaml{}, tc.manifestErr)
			clients := shared.NewClientFactory(clientsMock.MockClientFactory(), func(cf *shared.ClientFactory) {
				cf.AppClient().Manifest = manifestMock
				cf.SDKConfig = hooks.NewSDKConfigMock()
			})
			clients.SDKConfig.Hooks.Start = tc.startHook
			if tc.dotenv != "" {
				require.NoError(t, afero.WriteFile(clients.Fs, ".env", []byte(tc.dotenv), 0o600))
			}
			if tc.dotenvReadErr {
				clients.Fs = unreadableFs{clients.Fs}
			}
			installed := false
			originalInstallAppFunc := installAppFunc
			installAppFunc = func(_ context.Context, _ *shared.ClientFactory, _ types.SlackAuth, app types.App, _ string, _ bool) (types.App, api.DeveloperAppInstallResult, types.InstallState, error) {
				installed = true
				return app, api.DeveloperAppInstallResult{}, tc.installState, tc.installErr
			}
			t.Cleanup(func() { installAppFunc = originalInstallAppFunc })

			state, err := Run(ctx, clients, RunArgs{
				App:          types.App{AppID: "A123"},
				Auth:         types.SlackAuth{Token: "xoxp-123"},
				ShowTriggers: tc.showTriggers,
			})

			if tc.expectedErr != "" {
				assert.Equal(t, tc.expectedErr, slackerror.ToSlackError(err).Code)
			}
			if tc.expectedMsg != "" {
				assert.Equal(t, tc.expectedMsg, slackerror.ToSlackError(err).Message)
			}
			if tc.expectedOutput != "" {
				assert.Contains(t, clientsMock.GetCombinedOutput(), tc.expectedOutput)
			}
			if tc.expectedErr == "" && tc.expectedMsg == "" {
				assert.NoError(t, err)
			}
			if tc.expectList {
				manifestMock.AssertCalled(t, "GetManifestRemote", mock.Anything, "xoxp-123", "A123")
			} else {
				manifestMock.AssertNotCalled(t, "GetManifestRemote", mock.Anything, mock.Anything, mock.Anything)
			}
			assert.Equal(t, tc.expectedState, state)
			assert.Equal(t, tc.expectInstall, installed)
			if tc.sessionErr == nil {
				assert.Equal(t, teamID, clients.Config.TeamFlag)
			}
		})
	}
}

func Test_Run_localServer(t *testing.T) {
	teamID := "T123"
	teamName := "team"
	tests := map[string]struct {
		dotenv         string
		activity       bool
		activityErr    error
		cleanup        bool
		sdkManaged     bool
		startErr       error
		expectedAPIURL string
		expectedErr    string
		expectedOutput string
		expectedState  types.InstallState
	}{
		"returns success when the local app exits cleanly": {
			startErr:      slackerror.New(slackerror.ErrLocalAppRunCleanExit),
			expectedState: types.InstallSuccess,
		},
		"returns success when the local server stops without an error": {
			expectedState: types.InstallSuccess,
		},
		"returns the error unwrapped when the sdk hook fails": {
			startErr:    slackerror.New(slackerror.ErrSDKHookInvocationFailed),
			expectedErr: slackerror.ErrSDKHookInvocationFailed,
		},
		"wraps other local server errors as a local app run error": {
			startErr:    slackerror.New(slackerror.ErrSocketConnection),
			expectedErr: slackerror.ErrLocalAppRun,
		},
		"sets the api url from the local .env file": {
			dotenv:         "SLACK_API_URL=https://dev.slack.com/api/",
			expectedAPIURL: "https://dev.slack.com/api/",
			expectedState:  types.InstallSuccess,
		},
		"delegates the connection to the sdk when the sdk manages it": {
			sdkManaged:    true,
			expectedState: types.InstallSuccess,
		},
		"wraps errors from watching activity logs": {
			activity:    true,
			activityErr: slackerror.New(slackerror.ErrHTTPRequestFailed),
			expectedErr: slackerror.ErrLocalAppRun,
		},
		"deletes the app on terminate when cleanup is set": {
			cleanup:        true,
			expectedOutput: `Cleaned up local app install for "team"`,
			expectedState:  types.InstallSuccess,
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(slackcontext.MockContext(t.Context()))
			clientsMock := shared.NewClientsMock()
			clientsMock.API.On("ValidateSession", mock.Anything, "xoxp-123").Return(api.AuthSession{
				TeamID:   &teamID,
				TeamName: &teamName,
			}, nil)
			clientsMock.API.On("DeleteApp", mock.Anything, "xoxp-123", "A123").Return(nil)
			clientsMock.Auth.On("ResolveAPIHost", mock.Anything, mock.Anything, mock.Anything).Return("api host")
			clientsMock.Auth.On("ResolveLogstashHost", mock.Anything, mock.Anything).Return("logstash host")
			clientsMock.AddDefaultMocks()
			clients := shared.NewClientFactory(clientsMock.MockClientFactory(), func(cf *shared.ClientFactory) {
				cf.SDKConfig = hooks.NewSDKConfigMock()
			})
			clients.SDKConfig.Hooks.Start = hooks.HookScript{Name: "Start", Command: "npm start"}
			clients.SDKConfig.Config.SDKManagedConnection = tc.sdkManaged
			clients.Config.APIHostResolved = "https://slack.com"
			if tc.dotenv != "" {
				require.NoError(t, afero.WriteFile(clients.Fs, ".env", []byte(tc.dotenv), 0o600))
			}
			originalInstallAppFunc := installAppFunc
			installAppFunc = func(_ context.Context, _ *shared.ClientFactory, _ types.SlackAuth, app types.App, _ string, _ bool) (types.App, api.DeveloperAppInstallResult, types.InstallState, error) {
				return app, api.DeveloperAppInstallResult{}, types.InstallSuccess, nil
			}
			t.Cleanup(func() { installAppFunc = originalInstallAppFunc })
			untilDone := func(args mock.Arguments) { <-args.Get(0).(context.Context).Done() }
			connection, skipped := "Start", "WatchApp"
			if tc.sdkManaged {
				connection, skipped = "WatchApp", "Start"
			}
			serverMock := &localRunServerMock{}
			serverMock.On("WatchManifest", mock.Anything, mock.Anything, mock.Anything).Run(untilDone).Return(nil)
			serverMock.On("WatchActivityLogs", mock.Anything, "warn").Return(tc.activityErr)
			if tc.activity {
				serverMock.On(connection, mock.Anything).Run(untilDone).Return(nil)
			} else {
				serverMock.On(connection, mock.Anything).Return(tc.startErr)
			}
			serverMock.On("closeConnection", mock.Anything).Return()
			serverMock.On("stopDelegateProcess", mock.Anything).Return()
			var hosted LocalHostedContext

			state, err := Run(ctx, clients, RunArgs{
				Activity:      tc.activity,
				ActivityLevel: "warn",
				App:           types.App{AppID: "A123", TeamDomain: "ws", TeamID: "T123", IsDev: true},
				Auth:          types.SlackAuth{Token: "xoxp-123"},
				Cleanup:       tc.cleanup,
				newServer: func(_ *shared.ClientFactory, _ string, localHostedContext LocalHostedContext, _ hooks.SDKCLIConfig, _ string) localRunServer {
					hosted = localHostedContext
					return serverMock
				},
			})
			cancel()
			clients.CleanupWaitGroup.Wait()

			if tc.expectedErr != "" {
				assert.Equal(t, tc.expectedErr, slackerror.ToSlackError(err).Code)
			} else {
				require.NoError(t, err)
			}
			assert.Equal(t, tc.expectedState, state)
			if tc.expectedAPIURL != "" {
				assert.Equal(t, tc.expectedAPIURL, hosted.Variables["SLACK_API_URL"])
				clientsMock.Os.AssertCalled(t, "Setenv", "SLACK_API_URL", tc.expectedAPIURL)
			} else {
				assert.Equal(t, "https://slack.com/api/", hosted.Variables["SLACK_API_URL"])
				clientsMock.Os.AssertNotCalled(t, "Setenv", "SLACK_API_URL", mock.Anything)
			}
			if tc.activity {
				serverMock.AssertCalled(t, "WatchActivityLogs", mock.Anything, "warn")
			} else {
				serverMock.AssertCalled(t, connection, mock.Anything)
				serverMock.AssertNotCalled(t, "WatchActivityLogs", mock.Anything, mock.Anything)
			}
			serverMock.AssertNotCalled(t, skipped, mock.Anything)
			if tc.cleanup {
				clientsMock.API.AssertCalled(t, "DeleteApp", mock.Anything, "xoxp-123", "A123")
				assert.Contains(t, clientsMock.GetCombinedOutput(), tc.expectedOutput)
			} else {
				clientsMock.API.AssertNotCalled(t, "DeleteApp", mock.Anything, mock.Anything, mock.Anything)
			}
			serverMock.AssertCalled(t, "closeConnection", mock.Anything)
			serverMock.AssertCalled(t, "stopDelegateProcess", mock.Anything)
		})
	}
}

func Test_deleteAppOnTerminate(t *testing.T) {
	tests := map[string]struct {
		app            types.App
		auth           types.SlackAuth
		savedAuth      types.SlackAuth
		deleteErr      error
		expectedOutput []string
		expectedToken  string
		unexpected     string
	}{
		"deletes the app with a refreshed token when the login token has expired": {
			app:            types.App{AppID: "A123", TeamDomain: "ws", TeamID: "T123", IsDev: true},
			auth:           types.SlackAuth{TeamDomain: "ws", TeamID: "T123", UserID: "U123", Token: "xoxp-expired", RefreshToken: "xoxe-expired", ExpiresAt: 1},
			savedAuth:      types.SlackAuth{TeamDomain: "ws", TeamID: "T123", UserID: "U123", Token: "xoxp-refreshed", RefreshToken: "xoxe-refreshed", ExpiresAt: 4102444800},
			expectedOutput: []string{`Cleaned up local app install for "Team"`},
			expectedToken:  "xoxp-refreshed",
			unexpected:     "Local app cleanup failed",
		},
		"deletes the app with the saved login when the expired login can no longer rotate": {
			app:            types.App{AppID: "A123", TeamDomain: "ws", TeamID: "T123", IsDev: true},
			auth:           types.SlackAuth{TeamDomain: "ws", TeamID: "T123", UserID: "U123", Token: "xoxp-expired", ExpiresAt: 1},
			savedAuth:      types.SlackAuth{TeamDomain: "ws", TeamID: "T123", UserID: "U123", Token: "xoxp-login", RefreshToken: "xoxe-login", ExpiresAt: 4102444800},
			expectedOutput: []string{`Cleaned up local app install for "Team"`},
			expectedToken:  "xoxp-login",
			unexpected:     "Local app cleanup failed",
		},
		"deletes the app with the given token when the login does not expire": {
			app:            types.App{AppID: "A123", TeamDomain: "ws", TeamID: "T123", IsDev: true},
			auth:           types.SlackAuth{TeamDomain: "ws", TeamID: "T123", UserID: "U123", Token: "xoxp-given"},
			savedAuth:      types.SlackAuth{TeamDomain: "ws", TeamID: "T123", UserID: "U123", Token: "xoxp-saved", RefreshToken: "xoxe-saved", ExpiresAt: 4102444800},
			expectedOutput: []string{`Cleaned up local app install for "Team"`},
			expectedToken:  "xoxp-given",
			unexpected:     "Local app cleanup failed",
		},
		"prints that the local app was cleaned up when the delete succeeds": {
			app:            types.App{AppID: "A123", TeamDomain: "ws", TeamID: "T123", IsDev: true},
			expectedOutput: []string{`Cleaned up local app install for "Team"`},
			unexpected:     "Local app cleanup failed",
		},
		"prints a warning when the delete request fails": {
			app:       types.App{AppID: "A123", TeamDomain: "ws", TeamID: "T123", IsDev: true},
			deleteErr: slackerror.New(slackerror.ErrAppNotFound),
			expectedOutput: []string{
				`Cleaning up local app install for "Team" failed`,
				"Local app cleanup failed",
			},
			unexpected: "Cleaned up local app install",
		},
		"prints a warning when the app has no app ID": {
			app: types.App{TeamDomain: "ws", TeamID: "T123", IsDev: true},
			expectedOutput: []string{
				`Cleaning up local app install for "Team" failed`,
				"Local app cleanup failed",
			},
			unexpected: "Cleaned up local app install",
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := slackcontext.MockContext(t.Context())
			teamDomain := "ws"
			clientsMock := shared.NewClientsMock()
			clientsMock.Auth.On("ResolveAPIHost", mock.Anything, mock.Anything, mock.Anything).Return("api host")
			clientsMock.Auth.On("ResolveLogstashHost", mock.Anything, mock.Anything).Return("logstash host")
			clientsMock.API.On("ValidateSession", mock.Anything, mock.Anything).Return(api.AuthSession{TeamName: &teamDomain}, nil)
			clientsMock.API.On("DeleteApp", mock.Anything, mock.Anything, mock.Anything).Return(tc.deleteErr)
			clientsMock.Auth.On("RefreshAuth", mock.Anything, "T123", "U123").Return(tc.savedAuth, nil)
			clientsMock.AddDefaultMocks()
			clients := shared.NewClientFactory(clientsMock.MockClientFactory())
			auth := tc.auth
			if auth.Token == "" {
				auth = types.SlackAuth{TeamDomain: "ws", TeamID: "T123", Token: "xoxb-example"}
			}

			deleteAppOnTerminate(ctx, clients, auth, tc.app, "Team")

			for _, expected := range tc.expectedOutput {
				assert.Contains(t, clientsMock.GetCombinedOutput(), expected)
			}
			assert.NotContains(t, clientsMock.GetCombinedOutput(), tc.unexpected)
			if tc.expectedToken != "" {
				clientsMock.API.AssertCalled(t, "DeleteApp", mock.Anything, tc.expectedToken, tc.app.AppID)
			}
		})
	}
}
