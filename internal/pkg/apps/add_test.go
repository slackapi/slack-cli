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
	"github.com/slackapi/slack-cli/internal/app"
	"github.com/slackapi/slack-cli/internal/cache"
	"github.com/slackapi/slack-cli/internal/config"
	"github.com/slackapi/slack-cli/internal/shared"
	"github.com/slackapi/slack-cli/internal/shared/types"
	"github.com/slackapi/slack-cli/internal/slackcontext"
	"github.com/slackapi/slack-cli/internal/slackerror"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestEnvironmentAdd(t *testing.T) {
	assert.True(t, true, "should be true")
}

func Test_Add(t *testing.T) {
	mockTeamID := "T001"
	mockTeamDomain := "sandbox"
	mockUserID := "U001"
	mockAuth := types.SlackAuth{
		TeamID:     mockTeamID,
		TeamDomain: mockTeamDomain,
		Token:      "xoxe.xoxp-example",
		UserID:     mockUserID,
	}
	tests := map[string]struct {
		mockAuthSessionError error
		mockCreateError      error
		mockSkipLocalFs      bool
		expectedApp          types.App
		expectedError        error
		expectedSaved        bool
	}{
		"creates the app and saves it to the project apps file": {
			expectedApp: types.App{
				AppID:  "A001",
				TeamID: mockTeamID,
			},
			expectedSaved: true,
		},
		"creates the app without the apps file when app and token flags are set": {
			mockSkipLocalFs: true,
			expectedApp: types.App{
				AppID:  "A001",
				TeamID: mockTeamID,
			},
		},
		"returns an add app error when the auth session is invalid": {
			mockAuthSessionError: slackerror.New(slackerror.ErrInvalidAuth),
			expectedError:        slackerror.New(slackerror.ErrAddAppToProject),
		},
		"returns an add app error when creating the app fails": {
			mockCreateError: slackerror.New(slackerror.ErrAppCreate),
			expectedError:   slackerror.New(slackerror.ErrAddAppToProject),
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := slackcontext.MockContext(t.Context())
			clientsMock := shared.NewClientsMock()
			clientsMock.IO.On("IsTTY").Return(false)
			clientsMock.AddDefaultMocks()
			clientsMock.Auth.On("ResolveAPIHost", mock.Anything, mock.Anything, mock.Anything).Return("api host")
			clientsMock.Auth.On("ResolveLogstashHost", mock.Anything, mock.Anything).Return("logstash host")
			clientsMock.API.On("ValidateSession", mock.Anything, mock.Anything).
				Return(api.AuthSession{TeamID: &mockTeamID, TeamName: &mockTeamDomain, UserID: &mockUserID}, tc.mockAuthSessionError)
			clientsMock.API.On("CreateApp", mock.Anything, mock.Anything, mock.Anything, mock.Anything).
				Return(api.CreateAppResult{AppID: "A001"}, tc.mockCreateError)
			clientsMock.API.On("ValidateAppManifest", mock.Anything, mock.Anything, mock.Anything, mock.Anything).
				Return(api.ValidateAppManifestResult{}, nil)
			clientsMock.API.On("DeveloperAppInstall", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything).
				Return(api.DeveloperAppInstallResult{}, types.InstallSuccess, nil)
			manifestMock := &app.ManifestMockObject{}
			manifestMock.On("GetManifestLocal", mock.Anything, mock.Anything, mock.Anything).Return(types.SlackYaml{
				AppManifest: types.AppManifest{
					Metadata: &types.ManifestMetadata{MajorVersion: 2},
					Settings: &types.AppSettings{FunctionRuntime: types.SlackHosted},
				},
			}, nil)
			clientsMock.AppClient.Manifest = manifestMock
			mockProjectConfig := config.NewProjectConfigMock()
			mockProjectConfig.On("GetManifestSource", mock.Anything).Return(config.ManifestSourceLocal, nil)
			mockProjectCache := cache.NewCacheMock()
			mockProjectCache.On("GetManifestHash", mock.Anything, mock.Anything).Return(cache.Hash(""), nil)
			mockProjectCache.On("NewManifestHash", mock.Anything, mock.Anything).Return(cache.Hash(""), nil)
			mockProjectCache.On("SetManifestHash", mock.Anything, mock.Anything, mock.Anything).Return(nil)
			mockProjectConfig.On("Cache").Return(mockProjectCache)
			clientsMock.Config.ProjectConfig = mockProjectConfig
			if tc.mockSkipLocalFs {
				clientsMock.Config.AppFlag = "A001"
				clientsMock.Config.TokenFlag = mockAuth.Token
			}
			clients := shared.NewClientFactory(clientsMock.MockClientFactory())

			installState, app, err := Add(ctx, clients, mockAuth, types.App{}, "")
			if tc.expectedError != nil {
				assert.Equal(t, slackerror.ToSlackError(tc.expectedError).Code, slackerror.ToSlackError(err).Code)
				assert.Equal(t, types.App{}, app)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, types.InstallSuccess, installState)
			assert.Equal(t, tc.expectedApp.AppID, app.AppID)
			assert.Equal(t, tc.expectedApp.TeamID, app.TeamID)
			deployed, err := clients.AppClient().GetDeployed(ctx, mockTeamID)
			require.NoError(t, err)
			if tc.expectedSaved {
				assert.Equal(t, "A001", deployed.AppID)
			} else {
				assert.Empty(t, deployed.AppID)
			}
		})
	}
}
