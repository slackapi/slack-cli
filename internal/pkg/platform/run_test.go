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
	"testing"

	"github.com/slackapi/slack-cli/internal/api"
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

func Test_Run(t *testing.T) {
	teamID := "T123"
	teamName := "team"
	userID := "U123"
	tests := map[string]struct {
		sessionErr    error
		startHook     hooks.HookScript
		installState  types.InstallState
		installErr    error
		dotenv        string
		expectedState types.InstallState
		expectedErr   string
		expectInstall bool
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
			clientsMock.AddDefaultMocks()
			clients := shared.NewClientFactory(clientsMock.MockClientFactory(), func(cf *shared.ClientFactory) {
				cf.SDKConfig = hooks.NewSDKConfigMock()
			})
			clients.SDKConfig.Hooks.Start = tc.startHook
			if tc.dotenv != "" {
				require.NoError(t, afero.WriteFile(clients.Fs, ".env", []byte(tc.dotenv), 0o600))
			}
			installed := false
			originalInstallLocalAppFunc := installLocalAppFunc
			installLocalAppFunc = func(_ context.Context, _ *shared.ClientFactory, _ types.SlackAuth, app types.App, _ string, _ bool) (types.App, api.DeveloperAppInstallResult, types.InstallState, error) {
				installed = true
				return app, api.DeveloperAppInstallResult{}, tc.installState, tc.installErr
			}
			t.Cleanup(func() { installLocalAppFunc = originalInstallLocalAppFunc })

			state, err := Run(ctx, clients, RunArgs{
				App:  types.App{AppID: "A123"},
				Auth: types.SlackAuth{Token: "xoxp-123"},
			})

			if tc.expectedErr != "" {
				assert.Equal(t, tc.expectedErr, slackerror.ToSlackError(err).Code)
			} else {
				assert.NoError(t, err)
			}
			assert.Equal(t, tc.expectedState, state)
			assert.Equal(t, tc.expectInstall, installed)
			if tc.sessionErr == nil {
				assert.Equal(t, teamID, clients.Config.TeamFlag)
			}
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
