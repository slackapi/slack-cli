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

package sandbox

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/slackapi/slack-cli/internal/shared"
	"github.com/slackapi/slack-cli/internal/shared/types"
	"github.com/slackapi/slack-cli/internal/slackdeps"
	"github.com/slackapi/slack-cli/internal/slackerror"
	"github.com/slackapi/slack-cli/test/testutil"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestDeleteCommand(t *testing.T) {
	testToken := "xoxb-test-token"
	devAuth := types.SlackAuth{Token: testToken, UserID: "U123"}
	sandboxAuth := types.SlackAuth{Token: "xoxp-sandbox-token", TeamID: "T123", TeamDomain: "my-sandbox"}
	credentialsNotFound := slackerror.New(slackerror.ErrCredentialsNotFound)

	testutil.TableTestCommand(t, testutil.CommandTests{
		"deletes the sandbox and lists the remaining sandboxes": {
			CmdArgs: []string{"--token", testToken, "--sandbox-id", "T123", "--force"},
			Setup: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock, cf *shared.ClientFactory) {
				setupDeleteMocks(t, cm, devAuth, "T123", []types.Sandbox{
					{TeamID: "T456", Name: "other-sandbox", Domain: "other-sandbox", Status: "active", DateCreated: 1700000000},
				})
				cm.Auth.On("AuthWithTeamID", mock.Anything, "T123").Return(types.SlackAuth{}, credentialsNotFound)
			},
			ExpectedStdoutOutputs: []string{"Sandbox Deleted", "T123", "other-sandbox", "T456"},
		},
		"deletes the sandbox after the confirmation prompt": {
			CmdArgs: []string{"--token", testToken, "--sandbox-id", "E0123456"},
			Setup: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock, cf *shared.ClientFactory) {
				setupDeleteMocks(t, cm, devAuth, "E0123456", []types.Sandbox{})
				cm.IO.On("ConfirmPrompt", mock.Anything, "Are you sure you want to delete the sandbox?", mock.Anything).Return(true, nil)
				cm.Auth.On("AuthWithTeamID", mock.Anything, "E0123456").Return(types.SlackAuth{}, credentialsNotFound)
			},
			ExpectedStdoutOutputs: []string{"Sandbox Deleted", "E0123456"},
		},
		"does not delete the sandbox when the confirmation is declined": {
			CmdArgs: []string{"--token", testToken, "--sandbox-id", "T123"},
			Setup: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock, cf *shared.ClientFactory) {
				setupDeleteAuth(t, cm, devAuth)
				cm.IO.On("ConfirmPrompt", mock.Anything, "Are you sure you want to delete the sandbox?", mock.Anything).Return(false, nil)
			},
			ExpectedStdoutOutputs: []string{"Deletion cancelled"},
			ExpectedAsserts: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock) {
				cm.API.AssertNotCalled(t, "DeleteSandbox", mock.Anything, mock.Anything, mock.Anything)
			},
		},
		"returns the error and skips the cleanup when the delete fails": {
			CmdArgs: []string{"--token", testToken, "--sandbox-id", "T123", "--force"},
			Setup: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock, cf *shared.ClientFactory) {
				setupDeleteAuth(t, cm, devAuth)
				cm.API.On("DeleteSandbox", mock.Anything, testToken, "T123").Return(errors.New("api_error"))
			},
			ExpectedErrorStrings: []string{"api_error"},
			ExpectedAsserts: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock) {
				cm.Auth.AssertNotCalled(t, "AuthWithTeamID", mock.Anything, mock.Anything)
			},
		},
		"removes the saved credentials of the deleted sandbox without revoking them": {
			CmdArgs: []string{"--token", testToken, "--sandbox-id", "T123", "--force"},
			Setup: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock, cf *shared.ClientFactory) {
				setupDeleteMocks(t, cm, devAuth, "T123", []types.Sandbox{})
				cm.Auth.On("AuthWithTeamID", mock.Anything, "T123").Return(sandboxAuth, nil)
				cm.Auth.On("DeleteAuth", mock.Anything, sandboxAuth).Return(sandboxAuth, nil)
			},
			ExpectedStdoutOutputs: []string{"Logged out of the sandbox"},
			ExpectedAsserts: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock) {
				cm.Auth.AssertNotCalled(t, "RevokeToken", mock.Anything, mock.Anything)
			},
		},
		"warns and continues when checking the saved credentials fails": {
			CmdArgs: []string{"--token", testToken, "--sandbox-id", "T123", "--force"},
			Setup: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock, cf *shared.ClientFactory) {
				setupDeleteMocks(t, cm, devAuth, "T123", []types.Sandbox{})
				cm.Auth.On("AuthWithTeamID", mock.Anything, "T123").Return(types.SlackAuth{}, errors.New("read_failed"))
			},
			ExpectedStdoutOutputs: []string{"Failed to check credentials for the deleted sandbox T123: read_failed", "No sandboxes found"},
		},
		"warns and continues when removing the saved credentials fails": {
			CmdArgs: []string{"--token", testToken, "--sandbox-id", "T123", "--force"},
			Setup: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock, cf *shared.ClientFactory) {
				setupDeleteMocks(t, cm, devAuth, "T123", []types.Sandbox{})
				cm.Auth.On("AuthWithTeamID", mock.Anything, "T123").Return(sandboxAuth, nil)
				cm.Auth.On("DeleteAuth", mock.Anything, sandboxAuth).Return(types.SlackAuth{}, errors.New("write_failed"))
			},
			ExpectedStdoutOutputs: []string{"Failed to log out of the deleted sandbox T123: write_failed", "No sandboxes found"},
		},
		"removes only the apps of the deleted sandbox from project files": {
			CmdArgs: []string{"--token", testToken, "--sandbox-id", "T123", "--force"},
			Setup: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock, cf *shared.ClientFactory) {
				setupDeleteMocks(t, cm, devAuth, "T123", []types.Sandbox{})
				cm.Auth.On("AuthWithTeamID", mock.Anything, "T123").Return(types.SlackAuth{}, credentialsNotFound)
				cf.SDKConfig.WorkingDirectory = slackdeps.MockWorkingDirectory
				require.NoError(t, cm.AppClient.SaveDeployed(ctx, types.App{AppID: "A123", TeamID: "T123", TeamDomain: "my-sandbox"}))
				require.NoError(t, cm.AppClient.SaveDeployed(ctx, types.App{AppID: "A456", TeamID: "T456", TeamDomain: "other-team"}))
				require.NoError(t, cm.AppClient.SaveLocal(ctx, types.App{AppID: "A789", TeamID: "T123", TeamDomain: "my-sandbox", IsDev: true}))
			},
			ExpectedStdoutOutputs: []string{
				"Removed app A123 from project files",
				"Removed local app A789 from project files",
			},
			ExpectedAsserts: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock) {
				deployed, err := cm.AppClient.GetDeployed(ctx, "T123")
				require.NoError(t, err)
				assert.True(t, deployed.IsNew())
				local, err := cm.AppClient.GetLocal(ctx, "T123")
				require.NoError(t, err)
				assert.True(t, local.IsNew())
				other, err := cm.AppClient.GetDeployed(ctx, "T456")
				require.NoError(t, err)
				assert.Equal(t, "A456", other.AppID)
			},
		},
		"keeps project files when outside of a project": {
			CmdArgs: []string{"--token", testToken, "--sandbox-id", "T123", "--force"},
			Setup: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock, cf *shared.ClientFactory) {
				setupDeleteMocks(t, cm, devAuth, "T123", []types.Sandbox{})
				cm.Auth.On("AuthWithTeamID", mock.Anything, "T123").Return(types.SlackAuth{}, credentialsNotFound)
				cf.SDKConfig.WorkingDirectory = ""
				require.NoError(t, cm.AppClient.SaveDeployed(ctx, types.App{AppID: "A123", TeamID: "T123", TeamDomain: "my-sandbox"}))
			},
			ExpectedAsserts: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock) {
				deployed, err := cm.AppClient.GetDeployed(ctx, "T123")
				require.NoError(t, err)
				assert.Equal(t, "A123", deployed.AppID)
			},
		},
		"keeps project files when in a project subdirectory": {
			CmdArgs: []string{"--token", testToken, "--sandbox-id", "T123", "--force"},
			Setup: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock, cf *shared.ClientFactory) {
				setupDeleteMocks(t, cm, devAuth, "T123", []types.Sandbox{})
				cm.Auth.On("AuthWithTeamID", mock.Anything, "T123").Return(types.SlackAuth{}, credentialsNotFound)
				require.NoError(t, cm.AppClient.SaveDeployed(ctx, types.App{AppID: "A123", TeamID: "T123", TeamDomain: "my-sandbox"}))
				require.NoError(t, cm.AppClient.SaveLocal(ctx, types.App{AppID: "A789", TeamID: "T123", TeamDomain: "my-sandbox", IsDev: true}))
				// The working directory is a subdirectory of the project root
				cf.SDKConfig.WorkingDirectory = filepath.Dir(slackdeps.MockWorkingDirectory)
			},
			ExpectedAsserts: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock) {
				deployed, err := cm.AppClient.GetDeployed(ctx, "T123")
				require.NoError(t, err)
				assert.Equal(t, "A123", deployed.AppID)
				local, err := cm.AppClient.GetLocal(ctx, "T123")
				require.NoError(t, err)
				assert.Equal(t, "A789", local.AppID)
			},
		},
		"skips listing sandboxes when the deleted sandbox's own auth was used": {
			CmdArgs: []string{"--token", "xoxp-sandbox-token", "--sandbox-id", "T123", "--force"},
			Setup: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock, cf *shared.ClientFactory) {
				setupDeleteAuth(t, cm, sandboxAuth)
				cm.API.On("DeleteSandbox", mock.Anything, sandboxAuth.Token, "T123").Return(nil)
				cm.Auth.On("AuthWithTeamID", mock.Anything, "T123").Return(sandboxAuth, nil)
				cm.Auth.On("DeleteAuth", mock.Anything, sandboxAuth).Return(sandboxAuth, nil)
			},
			ExpectedStdoutOutputs: []string{"Sandbox Deleted"},
			ExpectedAsserts: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock) {
				cm.API.AssertNotCalled(t, "ListSandboxes", mock.Anything, mock.Anything, mock.Anything)
			},
		},
	}, func(cf *shared.ClientFactory) *cobra.Command {
		return NewDeleteCommand(cf)
	})
}

// setupDeleteAuth mocks resolving the --token flag to auth.
func setupDeleteAuth(t *testing.T, cm *shared.ClientsMock, auth types.SlackAuth) {
	t.Helper()
	cm.Auth.On("AuthWithToken", mock.Anything, auth.Token).Return(auth, nil)
	cm.Auth.On("ResolveAPIHost", mock.Anything, mock.Anything, mock.Anything).Return("https://api.slack.com")
	cm.Auth.On("ResolveLogstashHost", mock.Anything, mock.Anything).Return("https://slackb.com/events/cli")
	cm.AddDefaultMocks()
}

// setupDeleteMocks mocks a successful delete and the sandbox list that follows.
// Each case mocks AuthWithTeamID, since that decides what the cleanup does.
func setupDeleteMocks(t *testing.T, cm *shared.ClientsMock, auth types.SlackAuth, sandboxID string, remaining []types.Sandbox) {
	t.Helper()
	setupDeleteAuth(t, cm, auth)
	cm.API.On("DeleteSandbox", mock.Anything, auth.Token, sandboxID).Return(nil)
	cm.API.On("ListSandboxes", mock.Anything, auth.Token, "").Return(remaining, nil)
	cm.API.On("UsersInfo", mock.Anything, mock.Anything, mock.Anything).Return(&types.UserInfo{Profile: types.UserProfile{}}, nil)
}
