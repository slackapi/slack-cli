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

package apps

import (
	"testing"

	"github.com/slackapi/slack-cli/internal/api"
	"github.com/slackapi/slack-cli/internal/shared"
	"github.com/slackapi/slack-cli/internal/shared/types"
	"github.com/slackapi/slack-cli/internal/slackcontext"
	"github.com/slackapi/slack-cli/internal/slackerror"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

func Test_Uninstall(t *testing.T) {
	mockTeamName := "sandbox"
	tests := map[string]struct {
		app                 types.App
		mockSession         api.AuthSession
		mockSessionError    error
		mockUninstallError  error
		expectedApp         types.App
		expectedTeamName    string
		expectedErrorCode   string
		expectedUninstalled bool
	}{
		"uninstalls the app and returns the team name": {
			app:                 types.App{AppID: "A001", TeamID: "T001"},
			mockSession:         api.AuthSession{TeamName: &mockTeamName},
			expectedApp:         types.App{AppID: "A001", TeamID: "T001"},
			expectedTeamName:    "sandbox",
			expectedUninstalled: true,
		},
		"returns an app remove error when the auth session is invalid": {
			app:               types.App{AppID: "A001", TeamID: "T001"},
			mockSessionError:  slackerror.New(slackerror.ErrInvalidAuth),
			expectedErrorCode: slackerror.ErrAppRemove,
		},
		"returns an app remove error when the team has no app": {
			app:               types.App{},
			mockSession:       api.AuthSession{TeamName: &mockTeamName},
			expectedErrorCode: slackerror.ErrAppRemove,
		},
		"returns the app and team name with the uninstall error": {
			app:                 types.App{AppID: "A001", TeamID: "T001"},
			mockSession:         api.AuthSession{TeamName: &mockTeamName},
			mockUninstallError:  slackerror.New(slackerror.ErrAppNotFound),
			expectedApp:         types.App{AppID: "A001", TeamID: "T001"},
			expectedTeamName:    "sandbox",
			expectedErrorCode:   slackerror.ErrAppNotFound,
			expectedUninstalled: true,
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := slackcontext.MockContext(t.Context())
			clientsMock := shared.NewClientsMock()
			clientsMock.Auth.On("ResolveAPIHost", mock.Anything, mock.Anything, mock.Anything).Return("api host")
			clientsMock.Auth.On("ResolveLogstashHost", mock.Anything, mock.Anything).Return("logstash host")
			clientsMock.API.On("ValidateSession", mock.Anything, mock.Anything).Return(tc.mockSession, tc.mockSessionError)
			clientsMock.API.On("UninstallApp", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(tc.mockUninstallError)
			clientsMock.AddDefaultMocks()
			clients := shared.NewClientFactory(clientsMock.MockClientFactory())
			auth := types.SlackAuth{TeamDomain: "sandbox", Token: "xoxe.xoxp-example"}

			app, teamName, err := Uninstall(ctx, clients, "sandbox", tc.app, auth)

			assert.Equal(t, tc.expectedApp, app)
			assert.Equal(t, tc.expectedTeamName, teamName)
			assert.Equal(t, "sandbox", clients.Config.TeamFlag)
			if tc.expectedErrorCode != "" {
				assert.Equal(t, tc.expectedErrorCode, slackerror.ToSlackError(err).Code)
			} else {
				assert.NoError(t, err)
			}
			if tc.expectedUninstalled {
				clientsMock.API.AssertCalled(t, "UninstallApp", mock.Anything, auth.Token, tc.app.AppID, tc.app.TeamID)
			} else {
				clientsMock.API.AssertNotCalled(t, "UninstallApp", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
			}
		})
	}
}
