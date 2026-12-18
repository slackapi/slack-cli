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
	"context"
	"fmt"
	"testing"

	"github.com/slackapi/slack-cli/internal/api"
	"github.com/slackapi/slack-cli/internal/app"
	"github.com/slackapi/slack-cli/internal/config"
	"github.com/slackapi/slack-cli/internal/iostreams"
	"github.com/slackapi/slack-cli/internal/shared"
	"github.com/slackapi/slack-cli/internal/shared/types"
	"github.com/slackapi/slack-cli/internal/slackcontext"
	"github.com/slackapi/slack-cli/internal/slackdeps"
	"github.com/slackapi/slack-cli/internal/slackerror"
	"github.com/slackapi/slack-cli/test/testutil"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

var mockLinkAppID1 = "A001"
var mockLinkAppID2 = "A002"

var mockLinkSlackAuth1 = types.SlackAuth{
	Token:        "xoxp-example1",
	TeamDomain:   "team1",
	TeamID:       "T001",
	EnterpriseID: "E001",
	UserID:       "U001",
}

var mockLinkSlackAuth2 = types.SlackAuth{
	Token:      "xoxp-example2",
	TeamDomain: "team2",
	TeamID:     "T002",
	UserID:     "U002",
}

func Test_Apps_Link(t *testing.T) {
	testutil.TableTestCommand(t, testutil.CommandTests{
		"saves information about the provided deployed app": {
			Setup: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock, cf *shared.ClientFactory) {
				cm.AddDefaultMocks()
				setupAppLinkCommandMocks(t, ctx, cm, cf)
				cm.Prompts.On("PromptTeamSlackAuth", mock.Anything, mock.Anything, "Select the existing app team", (*types.PromptTeamSlackAuthConfig)(nil)).
					Return(&mockLinkSlackAuth1, nil)
				cm.IO.On("InputPrompt",
					mock.Anything,
					"Enter the existing app ID",
					mock.Anything,
				).Return(mockLinkAppID1, nil)
				cm.IO.On("SelectPrompt",
					mock.Anything,
					"Choose the app environment",
					mock.Anything,
					mock.Anything,
					mock.Anything,
				).Return(iostreams.SelectPromptResponse{
					Flag:   true,
					Option: "deployed",
				}, nil)
				cm.API.On(
					"GetAppStatus",
					mock.Anything,
					mockLinkSlackAuth1.Token,
					[]string{mockLinkAppID1},
					mockLinkSlackAuth1.TeamID,
				).Return(api.GetAppStatusResult{}, nil)
			},
			CmdArgs: []string{},
			ExpectedAsserts: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock) {
				expectedApp := types.App{
					AppID:        mockLinkAppID1,
					TeamDomain:   mockLinkSlackAuth1.TeamDomain,
					TeamID:       mockLinkSlackAuth1.TeamID,
					EnterpriseID: mockLinkSlackAuth1.EnterpriseID,
				}
				actualApp, err := cm.AppClient.GetDeployed(
					ctx,
					mockLinkSlackAuth1.TeamID,
				)
				require.NoError(t, err)
				assert.Equal(t, expectedApp, actualApp)
			},
		},
		"saves information about the provided local app": {
			Setup: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock, cf *shared.ClientFactory) {
				cm.AddDefaultMocks()
				setupAppLinkCommandMocks(t, ctx, cm, cf)
				cm.Prompts.On("PromptTeamSlackAuth", mock.Anything, mock.Anything, "Select the existing app team", (*types.PromptTeamSlackAuthConfig)(nil)).
					Return(&mockLinkSlackAuth2, nil)
				cm.IO.On("InputPrompt",
					mock.Anything,
					"Enter the existing app ID",
					mock.Anything,
				).Return(mockLinkAppID2, nil)
				cm.IO.On("SelectPrompt",
					mock.Anything,
					"Choose the app environment",
					mock.Anything,
					mock.Anything,
					mock.Anything,
				).Return(iostreams.SelectPromptResponse{
					Prompt: true,
					Option: "local",
				}, nil)
				cm.API.On(
					"GetAppStatus",
					mock.Anything,
					mockLinkSlackAuth2.Token,
					[]string{mockLinkAppID2},
					mockLinkSlackAuth2.TeamID,
				).Return(api.GetAppStatusResult{}, nil)
			},
			CmdArgs: []string{},
			ExpectedAsserts: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock) {
				expectedApp := types.App{
					AppID:      mockLinkAppID2,
					TeamDomain: mockLinkSlackAuth2.TeamDomain,
					TeamID:     mockLinkSlackAuth2.TeamID,
					IsDev:      true,
					UserID:     mockLinkSlackAuth2.UserID,
				}
				actualApp, err := cm.AppClient.GetLocal(
					ctx,
					mockLinkSlackAuth2.TeamID,
				)
				require.NoError(t, err)
				assert.Equal(t, expectedApp, actualApp)
			},
		},
		"saves information about the app team of the token flag without a team prompt": {
			Setup: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock, cf *shared.ClientFactory) {
				cm.AddDefaultMocks()
				setupAppLinkCommandMocks(t, ctx, cm, cf)
				cf.Config.TokenFlag = mockLinkSlackAuth1.Token
				cm.Auth.On("AuthWithToken", mock.Anything, mockLinkSlackAuth1.Token).
					Return(mockLinkSlackAuth1, nil)
				cm.IO.On("InputPrompt",
					mock.Anything,
					"Enter the existing app ID",
					mock.Anything,
				).Return(mockLinkAppID1, nil)
				cm.IO.On("SelectPrompt",
					mock.Anything,
					"Choose the app environment",
					mock.Anything,
					mock.Anything,
					mock.Anything,
				).Return(iostreams.SelectPromptResponse{
					Flag:   true,
					Option: "deployed",
				}, nil)
				cm.API.On(
					"GetAppStatus",
					mock.Anything,
					mockLinkSlackAuth1.Token,
					[]string{mockLinkAppID1},
					mockLinkSlackAuth1.TeamID,
				).Return(api.GetAppStatusResult{}, nil)
			},
			CmdArgs: []string{},
			ExpectedAsserts: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock) {
				cm.Auth.AssertCalled(t, "AuthWithToken", mock.Anything, mockLinkSlackAuth1.Token)
				cm.Auth.AssertCalled(t, "SetSelectedAuth", mock.Anything, mockLinkSlackAuth1, mock.Anything, mock.Anything)
				cm.Prompts.AssertNotCalled(t, "PromptTeamSlackAuth", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
				expectedApp := types.App{
					AppID:        mockLinkAppID1,
					TeamDomain:   mockLinkSlackAuth1.TeamDomain,
					TeamID:       mockLinkSlackAuth1.TeamID,
					EnterpriseID: mockLinkSlackAuth1.EnterpriseID,
				}
				actualApp, err := cm.AppClient.GetDeployed(
					ctx,
					mockLinkSlackAuth1.TeamID,
				)
				require.NoError(t, err)
				assert.Equal(t, expectedApp, actualApp)
			},
		},
		"errors when the team flag does not match the team of the token flag": {
			Setup: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock, cf *shared.ClientFactory) {
				cm.AddDefaultMocks()
				setupAppLinkCommandMocks(t, ctx, cm, cf)
				cf.Config.TokenFlag = mockLinkSlackAuth1.Token
				cf.Config.TeamFlag = mockLinkSlackAuth2.TeamID
				cm.Auth.On("AuthWithToken", mock.Anything, mockLinkSlackAuth1.Token).
					Return(mockLinkSlackAuth1, nil)
			},
			CmdArgs:       []string{},
			ExpectedError: slackerror.New(slackerror.ErrTeamNotFound),
			ExpectedAsserts: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock) {
				cm.Auth.AssertNotCalled(t, "SetSelectedAuth", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
				cm.Prompts.AssertNotCalled(t, "PromptTeamSlackAuth", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
			},
		},
		"avoids overwriting an app saved in json without confirmation": {
			Setup: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock, cf *shared.ClientFactory) {
				cm.AddDefaultMocks()
				setupAppLinkCommandMocks(t, ctx, cm, cf)
				existingApp := types.App{
					AppID:        mockLinkAppID1,
					TeamDomain:   mockLinkSlackAuth1.TeamDomain,
					TeamID:       mockLinkSlackAuth1.TeamID,
					EnterpriseID: mockLinkSlackAuth1.EnterpriseID,
				}
				err := cm.AppClient.SaveDeployed(ctx, existingApp)
				require.NoError(t, err)
				cm.Prompts.On("PromptTeamSlackAuth", mock.Anything, mock.Anything, "Select the existing app team", (*types.PromptTeamSlackAuthConfig)(nil)).
					Return(&mockLinkSlackAuth1, nil)
				cm.IO.On("InputPrompt",
					mock.Anything,
					"Enter the existing app ID",
					mock.Anything,
				).Return(mockLinkAppID2, nil)
				cm.IO.On("SelectPrompt",
					mock.Anything,
					"Choose the app environment",
					mock.Anything,
					mock.Anything,
					mock.Anything,
				).Return(iostreams.SelectPromptResponse{
					Prompt: true,
					Option: "deployed",
				}, nil)
				cm.API.On(
					"GetAppStatus",
					mock.Anything,
					mockLinkSlackAuth1.Token,
					[]string{mockLinkAppID2},
					mockLinkSlackAuth1.TeamID,
				).Return(api.GetAppStatusResult{}, nil)
			},
			CmdArgs: []string{},
			ExpectedAsserts: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock) {
				expectedApp := types.App{
					AppID:        mockLinkAppID1,
					TeamDomain:   mockLinkSlackAuth1.TeamDomain,
					TeamID:       mockLinkSlackAuth1.TeamID,
					EnterpriseID: mockLinkSlackAuth1.EnterpriseID,
				}
				actualApp, err := cm.AppClient.GetDeployed(
					ctx,
					mockLinkSlackAuth1.TeamID,
				)
				require.NoError(t, err)
				assert.Equal(t, expectedApp, actualApp)
			},
			ExpectedError: slackerror.New(slackerror.ErrAppFound).
				WithMessage("A saved app was found and cannot be overwritten").
				WithRemediation("Remove the app from this project or try again with --force"),
		},
		"avoids overwriting a matching app id for the team without confirmation": {
			Setup: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock, cf *shared.ClientFactory) {
				cm.AddDefaultMocks()
				setupAppLinkCommandMocks(t, ctx, cm, cf)
				existingApp := types.App{
					AppID:        mockLinkAppID1,
					TeamDomain:   mockLinkSlackAuth1.TeamDomain,
					TeamID:       mockLinkSlackAuth1.TeamID,
					EnterpriseID: mockLinkSlackAuth1.EnterpriseID,
				}
				err := cm.AppClient.SaveDeployed(ctx, existingApp)
				require.NoError(t, err)
				cm.Prompts.On("PromptTeamSlackAuth", mock.Anything, mock.Anything, "Select the existing app team", (*types.PromptTeamSlackAuthConfig)(nil)).
					Return(&mockLinkSlackAuth1, nil)
				cm.IO.On("InputPrompt",
					mock.Anything,
					"Enter the existing app ID",
					mock.Anything,
				).Return(mockLinkAppID1, nil)
				cm.IO.On("SelectPrompt",
					mock.Anything,
					"Choose the app environment",
					mock.Anything,
					mock.Anything,
					mock.Anything,
				).Return(iostreams.SelectPromptResponse{
					Prompt: true,
					Option: "local",
				}, nil)
				cm.API.On(
					"GetAppStatus",
					mock.Anything,
					mockLinkSlackAuth1.Token,
					[]string{mockLinkAppID1},
					mockLinkSlackAuth1.TeamID,
				).Return(api.GetAppStatusResult{}, nil)
			},
			CmdArgs: []string{},
			ExpectedAsserts: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock) {
				expectedApp := types.App{
					AppID:        mockLinkAppID1,
					TeamDomain:   mockLinkSlackAuth1.TeamDomain,
					TeamID:       mockLinkSlackAuth1.TeamID,
					EnterpriseID: mockLinkSlackAuth1.EnterpriseID,
				}
				actualApp, err := cm.AppClient.GetDeployed(
					ctx,
					mockLinkSlackAuth1.TeamID,
				)
				require.NoError(t, err)
				assert.Equal(t, expectedApp, actualApp)
				unsavedApp, err := cm.AppClient.GetLocal(
					ctx,
					mockLinkSlackAuth1.TeamID,
				)
				require.NoError(t, err)
				assert.True(t, unsavedApp.IsNew())
			},
			ExpectedError: slackerror.New(slackerror.ErrAppFound).
				WithMessage("A saved app was found and cannot be overwritten").
				WithRemediation("Remove the app from this project or try again with --force"),
		},
		"completes overwriting an app saved in json with confirmation": {
			Setup: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock, cf *shared.ClientFactory) {
				cm.AddDefaultMocks()
				setupAppLinkCommandMocks(t, ctx, cm, cf)
				existingApp := types.App{
					AppID:      mockLinkAppID2,
					TeamDomain: mockLinkSlackAuth2.TeamDomain,
					TeamID:     mockLinkSlackAuth2.TeamID,
					IsDev:      true,
					UserID:     mockLinkSlackAuth2.UserID,
				}
				err := cm.AppClient.SaveLocal(ctx, existingApp)
				require.NoError(t, err)
				cm.Prompts.On("PromptTeamSlackAuth", mock.Anything, mock.Anything, "Select the existing app team", (*types.PromptTeamSlackAuthConfig)(nil)).
					Return(&mockLinkSlackAuth2, nil)
				cm.IO.On("InputPrompt",
					mock.Anything,
					"Enter the existing app ID",
					mock.Anything,
				).Return(mockLinkAppID1, nil)
				cm.IO.On("SelectPrompt",
					mock.Anything,
					"Choose the app environment",
					mock.Anything,
					mock.Anything,
					mock.Anything,
				).Return(iostreams.SelectPromptResponse{
					Prompt: true,
					Option: "local",
				}, nil)
				cm.API.On(
					"GetAppStatus",
					mock.Anything,
					mockLinkSlackAuth2.Token,
					[]string{mockLinkAppID1},
					mockLinkSlackAuth2.TeamID,
				).Return(api.GetAppStatusResult{}, nil)
			},
			CmdArgs: []string{"--force"},
			ExpectedAsserts: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock) {
				expectedApp := types.App{
					AppID:      mockLinkAppID1,
					TeamDomain: mockLinkSlackAuth2.TeamDomain,
					TeamID:     mockLinkSlackAuth2.TeamID,
					IsDev:      true,
					UserID:     mockLinkSlackAuth2.UserID,
				}
				actualApp, err := cm.AppClient.GetLocal(
					ctx,
					mockLinkSlackAuth2.TeamID,
				)
				require.NoError(t, err)
				assert.Equal(t, expectedApp, actualApp)
			},
		},
		"refuses to write an app with app id not existing upstream": {
			Setup: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock, cf *shared.ClientFactory) {
				cm.AddDefaultMocks()
				setupAppLinkCommandMocks(t, ctx, cm, cf)
				cm.Prompts.On("PromptTeamSlackAuth", mock.Anything, mock.Anything, "Select the existing app team", (*types.PromptTeamSlackAuthConfig)(nil)).
					Return(&mockLinkSlackAuth1, nil)
				cm.IO.On("InputPrompt",
					mock.Anything,
					"Enter the existing app ID",
					mock.Anything,
				).Return(mockLinkAppID1, nil)
				cm.IO.On("SelectPrompt",
					mock.Anything,
					"Choose the app environment",
					mock.Anything,
					mock.Anything,
					mock.Anything,
				).Return(iostreams.SelectPromptResponse{
					Prompt: true,
					Option: "Deployed",
				}, nil)
				cm.API.On(
					"GetAppStatus",
					mock.Anything,
					mockLinkSlackAuth1.Token,
					[]string{mockLinkAppID1},
					mockLinkSlackAuth1.TeamID,
				).Return(
					api.GetAppStatusResult{},
					slackerror.New(slackerror.ErrAppNotFound),
				)
			},
			CmdArgs:       []string{},
			ExpectedError: slackerror.New(slackerror.ErrAppNotFound),
		},
		"links app when manifest source is local": {
			Setup: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock, cf *shared.ClientFactory) {
				cm.AddDefaultMocks()
				setupAppLinkCommandMocks(t, ctx, cm, cf)
				// Set manifest source to local
				if err := config.SetManifestSource(ctx, cm.Fs, cm.Os, config.ManifestSourceLocal); err != nil {
					require.FailNow(t, fmt.Sprintf("Failed to set the manifest source in the memory-based file system: %s", err))
				}
				cm.Prompts.On("PromptTeamSlackAuth", mock.Anything, mock.Anything, "Select the existing app team", (*types.PromptTeamSlackAuthConfig)(nil)).
					Return(&mockLinkSlackAuth1, nil)
				cm.IO.On("InputPrompt",
					mock.Anything,
					"Enter the existing app ID",
					mock.Anything,
				).Return(mockLinkAppID1, nil)
				cm.IO.On("SelectPrompt",
					mock.Anything,
					"Choose the app environment",
					mock.Anything,
					mock.Anything,
					mock.Anything,
				).Return(iostreams.SelectPromptResponse{
					Flag:   true,
					Option: "local",
				}, nil)
				cm.API.On(
					"GetAppStatus",
					mock.Anything,
					mockLinkSlackAuth1.Token,
					[]string{mockLinkAppID1},
					mockLinkSlackAuth1.TeamID,
				).Return(api.GetAppStatusResult{}, nil)
			},
			CmdArgs: []string{},
			ExpectedAsserts: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock) {
				expectedApp := types.App{
					AppID:        mockLinkAppID1,
					TeamDomain:   mockLinkSlackAuth1.TeamDomain,
					TeamID:       mockLinkSlackAuth1.TeamID,
					EnterpriseID: mockLinkSlackAuth1.EnterpriseID,
					UserID:       mockLinkSlackAuth1.UserID,
					IsDev:        true,
				}
				actualApp, err := cm.AppClient.GetLocal(
					ctx,
					mockLinkSlackAuth1.TeamID,
				)
				require.NoError(t, err)
				assert.Equal(t, expectedApp, actualApp)
				// Assert manifest source info is displayed
				output := cm.GetCombinedOutput()
				assert.Contains(t, output, "App Manifest")
				assert.Contains(t, output, `"project" (local)`)
			},
		},
		"links app when manifest source is remote": {
			Setup: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock, cf *shared.ClientFactory) {
				cm.AddDefaultMocks()
				setupAppLinkCommandMocks(t, ctx, cm, cf)
				// Set manifest source to remote
				if err := config.SetManifestSource(ctx, cm.Fs, cm.Os, config.ManifestSourceRemote); err != nil {
					require.FailNow(t, fmt.Sprintf("Failed to set the manifest source in the memory-based file system: %s", err))
				}
				cm.Prompts.On("PromptTeamSlackAuth", mock.Anything, mock.Anything, "Select the existing app team", (*types.PromptTeamSlackAuthConfig)(nil)).
					Return(&mockLinkSlackAuth1, nil)
				cm.IO.On("InputPrompt",
					mock.Anything,
					"Enter the existing app ID",
					mock.Anything,
				).Return(mockLinkAppID1, nil)
				cm.IO.On("SelectPrompt",
					mock.Anything,
					"Choose the app environment",
					mock.Anything,
					mock.Anything,
					mock.Anything,
				).Return(iostreams.SelectPromptResponse{
					Flag:   true,
					Option: "local",
				}, nil)
				cm.API.On(
					"GetAppStatus",
					mock.Anything,
					mockLinkSlackAuth1.Token,
					[]string{mockLinkAppID1},
					mockLinkSlackAuth1.TeamID,
				).Return(api.GetAppStatusResult{}, nil)
			},
			CmdArgs: []string{},
			ExpectedAsserts: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock) {
				expectedApp := types.App{
					AppID:        mockLinkAppID1,
					TeamDomain:   mockLinkSlackAuth1.TeamDomain,
					TeamID:       mockLinkSlackAuth1.TeamID,
					EnterpriseID: mockLinkSlackAuth1.EnterpriseID,
					UserID:       mockLinkSlackAuth1.UserID,
					IsDev:        true,
				}
				actualApp, err := cm.AppClient.GetLocal(
					ctx,
					mockLinkSlackAuth1.TeamID,
				)
				require.NoError(t, err)
				assert.Equal(t, expectedApp, actualApp)
				// Assert manifest source info is displayed
				output := cm.GetCombinedOutput()
				assert.Contains(t, output, "App Manifest")
				assert.Contains(t, output, `"app settings" (remote)`)
			},
		},
	}, func(clients *shared.ClientFactory) *cobra.Command {
		clients.SDKConfig.WorkingDirectory = "."
		return NewLinkCommand(clients)
	})
}

func Test_Apps_LinkAppHeaderSection(t *testing.T) {
	tests := map[string]struct {
		expectedOutputs []string
	}{
		"Displays app link header with base information": {
			expectedOutputs: []string{
				"Add an existing app from app settings",
				"Find your existing apps at: https://api.slack.com/apps",
			},
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := slackcontext.MockContext(t.Context())
			clientsMock := shared.NewClientsMock()
			clientsMock.AddDefaultMocks()
			clients := shared.NewClientFactory(clientsMock.MockClientFactory())

			LinkAppHeaderSection(ctx, clients)

			output := clientsMock.GetCombinedOutput()
			for _, expectedOutput := range tc.expectedOutputs {
				require.Contains(t, output, expectedOutput)
			}
		})
	}
}

func setupAppLinkCommandMocks(t *testing.T, ctx context.Context, cm *shared.ClientsMock, cf *shared.ClientFactory) {
	projectDirPath := slackdeps.MockWorkingDirectory
	cm.Os.On("Getwd").Return(projectDirPath, nil)

	// Setup a legit slack project, so that the config.json file can be read
	if _, err := config.CreateProjectConfigDir(ctx, cm.Fs, projectDirPath); err != nil {
		require.FailNow(t, fmt.Sprintf("Failed to create the project config directory in the memory-based file system: %s", err))
	}

	if _, err := config.CreateProjectHooksJSONFile(cm.Fs, projectDirPath, []byte("{}")); err != nil {
		require.FailNow(t, fmt.Sprintf("Failed to create the hooks file in the memory-based file system: %s", err))
	}

	if err := config.SetManifestSource(ctx, cm.Fs, cm.Os, config.ManifestSourceRemote); err != nil {
		require.FailNow(t, fmt.Sprintf("Failed to set the manifest source in the memory-based file system: %s", err))
	}

	// Mock manifest
	manifestMock := &app.ManifestMockObject{}
	manifestMock.On("GetManifestLocal", mock.Anything, mock.Anything, mock.Anything).Return(types.SlackYaml{}, nil)
	cf.AppClient().Manifest = manifestMock
}
