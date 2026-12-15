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

package triggers

import (
	"bytes"
	"context"
	"fmt"
	"testing"

	"github.com/slackapi/slack-cli/internal/cmdutil"
	"github.com/slackapi/slack-cli/internal/iostreams"
	"github.com/slackapi/slack-cli/internal/prompts"
	"github.com/slackapi/slack-cli/internal/shared"
	"github.com/slackapi/slack-cli/internal/shared/types"
	"github.com/slackapi/slack-cli/internal/slackcontext"
	"github.com/slackapi/slack-cli/internal/slackerror"
	"github.com/slackapi/slack-cli/test/testutil"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestTriggersAccessCommand(t *testing.T) {
	var appSelectTeardown func()
	var user1Profile = types.UserProfile{DisplayName: "USER1"}
	var user2Profile = types.UserProfile{DisplayName: "USER2"}

	testutil.TableTestCommand(t, testutil.CommandTests{
		"pass flags to set access to app collaborators": {
			CmdArgs:         []string{"--trigger-id", fakeTriggerID, "--app-collaborators"},
			ExpectedOutputs: []string{fmt.Sprintf("Trigger '%s'", fakeTriggerID), "app collaborator"},
			Setup: func(t *testing.T, ctx context.Context, clientsMock *shared.ClientsMock, clients *shared.ClientFactory) {
				appSelectTeardown = setupMockAccessAppSelection(installedProdApp)
				// get current access type
				clientsMock.API.On("TriggerPermissionsList", mock.Anything, mock.Anything, mock.Anything).
					Return(types.PermissionEveryone, []string{}, nil).Once()
				// set access type to collaborators
				clientsMock.API.On("TriggerPermissionsSet", mock.Anything, mock.Anything, mock.Anything, mock.Anything, types.PermissionAppCollaborators, "").
					Return([]string{"collaborator_ID"}, nil)
				// get access type from backend to display
				clientsMock.API.On("TriggerPermissionsList", mock.Anything, mock.Anything, mock.Anything).
					Return(types.PermissionAppCollaborators, []string{"collaborator_ID"}, nil).Once()
				// display user info for updated access
				clientsMock.API.On("UsersInfo", mock.Anything, mock.Anything, "collaborator_ID").
					Return(&types.UserInfo{}, nil).Once()

				clientsMock.AddDefaultMocks()
				err := clients.AppClient().SaveDeployed(ctx, fakeApp)
				require.NoError(t, err, "Cant write apps.json")
			},
			Teardown: func() {
				appSelectTeardown()
			},
		},

		"pass flags to set access to everyone/public for a workspace app": {
			CmdArgs: []string{"--trigger-id", fakeTriggerID, "--everyone"},
			ExpectedOutputs: []string{fmt.Sprintf(
				"Trigger '%s'", fakeTriggerID),
				"everyone in the workspace",
			},
			Setup: func(t *testing.T, ctx context.Context, clientsMock *shared.ClientsMock, clients *shared.ClientFactory) {
				appSelectTeardown = setupMockAccessAppSelection(installedProdApp)
				// get current access type
				clientsMock.API.On("TriggerPermissionsList", mock.Anything, mock.Anything, mock.Anything).
					Return(types.PermissionAppCollaborators, []string{"collaborator_ID"}, nil).Once()
				// display user info for current access
				clientsMock.API.On("UsersInfo", mock.Anything, mock.Anything, "collaborator_ID").
					Return(&types.UserInfo{}, nil).Once()
				// set access type to everyone
				clientsMock.API.On("TriggerPermissionsSet", mock.Anything, mock.Anything, fakeTriggerID, mock.Anything, types.PermissionEveryone, "").
					Return([]string{}, nil)
				// get access type from backend to display
				clientsMock.API.On("TriggerPermissionsList", mock.Anything, mock.Anything, mock.Anything).
					Return(types.PermissionEveryone, []string{}, nil).Once()

				clientsMock.AddDefaultMocks()
				err := clients.AppClient().SaveDeployed(ctx, fakeApp)
				require.NoError(t, err, "Cant write apps.json")
			},
			Teardown: func() {
				appSelectTeardown()
			},
		},

		"pass flags to set access to everyone/public for an org app": {
			CmdArgs: []string{"--trigger-id", fakeTriggerID, "--everyone"},
			ExpectedOutputs: []string{
				fmt.Sprintf("Trigger '%s'", fakeTriggerID),
				"everyone in all workspaces in this org granted to this app",
			},
			Setup: func(t *testing.T, ctx context.Context, clientsMock *shared.ClientsMock, clients *shared.ClientFactory) {
				appSelectTeardown = setupMockAccessAppSelection(installedProdOrgApp)
				// get current access type
				clientsMock.API.On("TriggerPermissionsList", mock.Anything, mock.Anything, mock.Anything).
					Return(types.PermissionAppCollaborators, []string{"collaborator_ID"}, nil).Once()
				// display user info for current access
				clientsMock.API.On("UsersInfo", mock.Anything, mock.Anything, "collaborator_ID").
					Return(&types.UserInfo{}, nil).Once()
				// set access type to everyone
				clientsMock.API.On("TriggerPermissionsSet", mock.Anything, mock.Anything, fakeTriggerID, mock.Anything, types.PermissionEveryone, "").
					Return([]string{}, nil)
				// get access type from backend to display
				clientsMock.API.On("TriggerPermissionsList", mock.Anything, mock.Anything, mock.Anything).
					Return(types.PermissionEveryone, []string{}, nil).Once()

				clientsMock.AddDefaultMocks()
				err := clients.AppClient().SaveDeployed(ctx, fakeApp)
				require.NoError(t, err, "Cant write apps.json")
			},
			Teardown: func() {
				appSelectTeardown()
			},
		},

		"pass flags to grant access to specific users (previous access: app collaborators)": {
			CmdArgs:         []string{"--trigger-id", fakeTriggerID, "--users", "user1, user2", "--grant", "--include-app-collaborators=false"},
			ExpectedOutputs: []string{"Users added", fmt.Sprintf("Trigger '%s'", fakeTriggerID), "these users", "USER1", "USER2"},
			Setup: func(t *testing.T, ctx context.Context, clientsMock *shared.ClientsMock, clients *shared.ClientFactory) {
				appSelectTeardown = setupMockAccessAppSelection(installedProdApp)
				// get current access type
				clientsMock.API.On("TriggerPermissionsList", mock.Anything, mock.Anything, mock.Anything).
					Return(types.PermissionAppCollaborators, []string{"collaborator_ID"}, nil).Once()
				// display user info for current access
				clientsMock.API.On("UserInfo", mock.Anything, mock.Anything, "collaborator_ID").
					Return(&types.UserInfo{}, nil).Once()
				// set access type to named_entities
				clientsMock.API.On("TriggerPermissionsSet", mock.Anything, mock.Anything, fakeTriggerID, "USER1,USER2", types.PermissionNamedEntities, "users").
					Return([]string{}, nil)
				// get access type from backend to display
				clientsMock.API.On("TriggerPermissionsList", mock.Anything, mock.Anything, mock.Anything).
					Return(types.PermissionNamedEntities, []string{"USER1", "USER2"}, nil).Once()
				// display user info for updated access
				clientsMock.API.On("UsersInfo", mock.Anything, mock.Anything, "USER1").
					Return(&types.UserInfo{RealName: "User One", Name: "USER1", Profile: user1Profile}, nil).Once()
				clientsMock.API.On("UsersInfo", mock.Anything, mock.Anything, "USER2").
					Return(&types.UserInfo{RealName: "User Two", Name: "USER2", Profile: user2Profile}, nil).Once()

				clientsMock.AddDefaultMocks()
				err := clients.AppClient().SaveDeployed(ctx, fakeApp)
				require.NoError(t, err, "Cant write apps.json")
			},
			Teardown: func() {
				appSelectTeardown()
			},
		},

		"pass flags to grant access to specific channels (previous access: app collaborators)": {
			CmdArgs:         []string{"--trigger-id", fakeTriggerID, "--channels", "channel1, channel2", "--grant", "--include-app-collaborators=false"},
			ExpectedOutputs: []string{"Channels added", fmt.Sprintf("Trigger '%s'", fakeTriggerID), "all members of these channels", "CHANNEL1", "CHANNEL2"},
			Setup: func(t *testing.T, ctx context.Context, clientsMock *shared.ClientsMock, clients *shared.ClientFactory) {
				appSelectTeardown = setupMockAccessAppSelection(installedProdApp)
				// get current access type
				clientsMock.API.On("TriggerPermissionsList", mock.Anything, mock.Anything, mock.Anything).
					Return(types.PermissionAppCollaborators, []string{"collaborator_ID"}, nil).Once()
				// display user info for current access
				clientsMock.API.On("UserInfo", mock.Anything, mock.Anything, "collaborator_ID").
					Return(&types.UserInfo{}, nil).Once()
				// set access type to named_entities
				clientsMock.API.On("TriggerPermissionsSet", mock.Anything, mock.Anything, fakeTriggerID, "CHANNEL1,CHANNEL2", types.PermissionNamedEntities, "channels").
					Return([]string{}, nil)
				// get access type from backend to display
				clientsMock.API.On("TriggerPermissionsList", mock.Anything, mock.Anything, mock.Anything).
					Return(types.PermissionNamedEntities, []string{"CHANNEL1", "CHANNEL2"}, nil).Once()
				// display channel info for updated access
				clientsMock.API.On("ChannelsInfo", mock.Anything, mock.Anything, "CHANNEL1").
					Return(&types.ChannelInfo{ID: "CHANNEL1", Name: "Channel One"}, nil).Once()
				clientsMock.API.On("ChannelsInfo", mock.Anything, mock.Anything, "CHANNEL2").
					Return(&types.ChannelInfo{ID: "CHANNEL2", Name: "Channel Two"}, nil).Once()

				clientsMock.AddDefaultMocks()
				err := clients.AppClient().SaveDeployed(ctx, fakeApp)
				require.NoError(t, err, "Cant write apps.json")
			},
			Teardown: func() {
				appSelectTeardown()
			},
		},
		"pass flags to grant access to specific team (previous access: app collaborators)": {
			CmdArgs:         []string{"--trigger-id", fakeTriggerID, "--workspaces", "team1", "--grant"},
			ExpectedOutputs: []string{"Workspace added", fmt.Sprintf("Trigger '%s'", fakeTriggerID), "all members of this workspace", "TEAM1"},
			Setup: func(t *testing.T, ctx context.Context, clientsMock *shared.ClientsMock, clients *shared.ClientFactory) {
				appSelectTeardown = setupMockAccessAppSelection(installedProdApp)
				// get current access type
				clientsMock.API.On("TriggerPermissionsList", mock.Anything, mock.Anything, mock.Anything).
					Return(types.PermissionAppCollaborators, []string{"collaborator_ID"}, nil).Once()
				// display user info for current access
				clientsMock.API.On("UserInfo", mock.Anything, mock.Anything, "collaborator_ID").
					Return(&types.UserInfo{}, nil).Once()
				// confirm to add app collaborators
				clientsMock.IO.On("ConfirmPrompt", mock.Anything, "Include app collaborators?", mock.Anything).Return(true, nil)
				// set access type to named_entities
				clientsMock.API.On("TriggerPermissionsSet", mock.Anything, mock.Anything, fakeTriggerID, "collaborator_ID", types.PermissionNamedEntities, "users").
					Return([]string{}, nil)
				clientsMock.API.On("TriggerPermissionsAddEntities", mock.Anything, mock.Anything, fakeTriggerID, "TEAM1", "workspaces").
					Return(nil)
				// get access type from backend to display
				clientsMock.API.On("TriggerPermissionsList", mock.Anything, mock.Anything, mock.Anything).
					Return(types.PermissionNamedEntities, []string{"collaborator_ID", "TEAM1"}, nil).Once()
				clientsMock.API.On("UserInfo", mock.Anything, mock.Anything, "collaborator_ID").
					Return(&types.UserInfo{}, nil).Once()
				// display workspace info for updated access
				clientsMock.API.On("TeamsInfo", mock.Anything, mock.Anything, "TEAM1").
					Return(&types.TeamInfo{ID: "TEAM1", Name: "Team One"}, nil).Once()
				// no-op add-collaborators
				clientsMock.API.On("ListCollaborators", mock.Anything, mock.Anything, mock.Anything).Return([]types.SlackUser{}, nil)

				clientsMock.AddDefaultMocks()
				err := clients.AppClient().SaveDeployed(ctx, fakeApp)
				require.NoError(t, err, "Cant write apps.json")
			},
			Teardown: func() {
				appSelectTeardown()
			},
		},
		"pass flags to grant access to specific teams with include-app-collaborators flag provided (previous access: app collaborators)": {
			CmdArgs:         []string{"--trigger-id", fakeTriggerID, "--workspaces", "team1", "--grant", "--include-app-collaborators"},
			ExpectedOutputs: []string{"Workspace added", fmt.Sprintf("Trigger '%s'", fakeTriggerID), "all members of this workspace", "TEAM1"},
			Setup: func(t *testing.T, ctx context.Context, clientsMock *shared.ClientsMock, clients *shared.ClientFactory) {
				appSelectTeardown = setupMockAccessAppSelection(installedProdApp)
				// get current access type
				clientsMock.API.On("TriggerPermissionsList", mock.Anything, mock.Anything, mock.Anything).
					Return(types.PermissionAppCollaborators, []string{"collaborator_ID"}, nil).Once()
				// display user info for current access
				clientsMock.API.On("UserInfo", mock.Anything, mock.Anything, "collaborator_ID").
					Return(&types.UserInfo{}, nil).Once()
				// set access type to named_entities
				clientsMock.API.On("TriggerPermissionsSet", mock.Anything, mock.Anything, fakeTriggerID, "collaborator_ID", types.PermissionNamedEntities, "users").
					Return([]string{}, nil)
				clientsMock.API.On("TriggerPermissionsAddEntities", mock.Anything, mock.Anything, fakeTriggerID, "TEAM1", "workspaces").
					Return(nil)
				// get access type from backend to display
				clientsMock.API.On("TriggerPermissionsList", mock.Anything, mock.Anything, mock.Anything).
					Return(types.PermissionNamedEntities, []string{"collaborator_ID", "TEAM1"}, nil).Once()
				clientsMock.API.On("UserInfo", mock.Anything, mock.Anything, "collaborator_ID").
					Return(&types.UserInfo{}, nil).Once()
				// display workspace info for updated access
				clientsMock.API.On("TeamsInfo", mock.Anything, mock.Anything, "TEAM1").
					Return(&types.TeamInfo{ID: "TEAM1", Name: "Team One"}, nil).Once()
				// no-op add-collaborators
				clientsMock.API.On("ListCollaborators", mock.Anything, mock.Anything, mock.Anything).Return([]types.SlackUser{}, nil)

				clientsMock.AddDefaultMocks()
				err := clients.AppClient().SaveDeployed(ctx, fakeApp)
				require.NoError(t, err, "Cant write apps.json")
			},
			Teardown: func() {
				appSelectTeardown()
			},
		},

		"pass flags to grant access to specific users and channels (previous access: app collaborators)": {
			CmdArgs:         []string{"--trigger-id", fakeTriggerID, "--users", "user1, user2", "--channels", "channel1, channel2", "--grant"},
			ExpectedOutputs: []string{"Users added", "Channels added", fmt.Sprintf("Trigger '%s'", fakeTriggerID), "these users", "all members of these channels", "USER1", "USER2", "CHANNEL1", "CHANNEL2"},
			Setup: func(t *testing.T, ctx context.Context, clientsMock *shared.ClientsMock, clients *shared.ClientFactory) {
				appSelectTeardown = setupMockAccessAppSelection(installedProdApp)
				// get current access type
				clientsMock.API.On("TriggerPermissionsList", mock.Anything, mock.Anything, mock.Anything).
					Return(types.PermissionAppCollaborators, []string{"collaborator_ID"}, nil).Once()
				// display user info for current access
				clientsMock.API.On("UserInfo", mock.Anything, mock.Anything, "collaborator_ID").
					Return(&types.UserInfo{}, nil).Once()
				// confirm to add app collaborators
				clientsMock.IO.On("ConfirmPrompt", mock.Anything, "Include app collaborators?", mock.Anything).Return(true, nil)
				// set access type to named_entities
				clientsMock.API.On("TriggerPermissionsSet", mock.Anything, mock.Anything, fakeTriggerID, "collaborator_ID", types.PermissionNamedEntities, "users").Maybe().
					Return([]string{}, nil)
				clientsMock.API.On("TriggerPermissionsAddEntities", mock.Anything, mock.Anything, fakeTriggerID, "USER1,USER2", types.PermissionNamedEntities, "users").Maybe().
					Return([]string{}, nil)
				clientsMock.API.On("TriggerPermissionsSet", mock.Anything, mock.Anything, fakeTriggerID, "CHANNEL1,CHANNEL2", types.PermissionNamedEntities, "channels").Maybe().
					Return([]string{}, nil)
				clientsMock.API.On("TriggerPermissionsAddEntities", mock.Anything, mock.Anything, fakeTriggerID, "CHANNEL1,CHANNEL2", "channels").Maybe().
					Return(nil)
				clientsMock.API.On("TriggerPermissionsAddEntities", mock.Anything, mock.Anything, fakeTriggerID, "USER1,USER2", "users").Maybe().
					Return(nil)
				// get access type from backend to display
				clientsMock.API.On("TriggerPermissionsList", mock.Anything, mock.Anything, mock.Anything).
					Return(types.PermissionNamedEntities, []string{"USER1", "USER2", "CHANNEL1", "CHANNEL2"}, nil).Once()
				// display user info for updated access
				clientsMock.API.On("UsersInfo", mock.Anything, mock.Anything, "USER1").
					Return(&types.UserInfo{RealName: "User One", Name: "USER1", Profile: user1Profile}, nil).Once()
				clientsMock.API.On("UsersInfo", mock.Anything, mock.Anything, "USER2").
					Return(&types.UserInfo{RealName: "User Two", Name: "USER2", Profile: user2Profile}, nil).Once()

				// display channel info for updated access
				clientsMock.API.On("ChannelsInfo", mock.Anything, mock.Anything, "CHANNEL1").
					Return(&types.ChannelInfo{ID: "CHANNEL1", Name: "Channel One"}, nil).Once()
				clientsMock.API.On("ChannelsInfo", mock.Anything, mock.Anything, "CHANNEL2").
					Return(&types.ChannelInfo{ID: "CHANNEL2", Name: "Channel Two"}, nil).Once()

				// no-op add-collaborators
				clientsMock.API.On("ListCollaborators", mock.Anything, mock.Anything, mock.Anything).Return([]types.SlackUser{}, nil)

				clientsMock.AddDefaultMocks()
				err := clients.AppClient().SaveDeployed(ctx, fakeApp)
				require.NoError(t, err, "Cant write apps.json")
			},
			Teardown: func() {
				appSelectTeardown()
			},
		},
		"pass flags to grant access to specific users (previous access: named_entities)": {
			CmdArgs:         []string{"--trigger-id", fakeTriggerID, "--users", "USER2", "--grant"},
			ExpectedOutputs: []string{"User added", fmt.Sprintf("Trigger '%s'", fakeTriggerID), "these users", "USER1", "USER2"},
			Setup: func(t *testing.T, ctx context.Context, clientsMock *shared.ClientsMock, clients *shared.ClientFactory) {
				appSelectTeardown = setupMockAccessAppSelection(installedProdApp)
				// get current access type
				clientsMock.API.On("TriggerPermissionsList", mock.Anything, mock.Anything, mock.Anything).
					Return(types.PermissionNamedEntities, []string{"USER1"}, nil).Once()
				// display user info for current access
				clientsMock.API.On("UserInfo", mock.Anything, mock.Anything, "USER1").
					Return(&types.UserInfo{}, nil).Once()
				// add users to named_entities ACL
				clientsMock.API.On("TriggerPermissionsAddEntities", mock.Anything, mock.Anything, fakeTriggerID, "USER2", "users").
					Return(nil)
				// get access type from backend to display
				clientsMock.API.On("TriggerPermissionsList", mock.Anything, mock.Anything, mock.Anything).
					Return(types.PermissionNamedEntities, []string{"USER1", "USER2"}, nil).Once()
				// display user info for updated access
				clientsMock.API.On("UsersInfo", mock.Anything, mock.Anything, "USER1").
					Return(&types.UserInfo{RealName: "User One", Name: "USER1", Profile: user1Profile}, nil).Once()
				clientsMock.API.On("UsersInfo", mock.Anything, mock.Anything, "USER2").
					Return(&types.UserInfo{RealName: "User Two", Name: "USER2", Profile: user2Profile}, nil).Once()

				clientsMock.AddDefaultMocks()
				err := clients.AppClient().SaveDeployed(ctx, fakeApp)
				require.NoError(t, err, "Cant write apps.json")
			},
			Teardown: func() {
				appSelectTeardown()
			},
		},

		"pass flags to grant access to specific channels (previous access: named_entities)": {
			CmdArgs:         []string{"--trigger-id", fakeTriggerID, "--channels", "CHANNEL2", "--grant"},
			ExpectedOutputs: []string{"Channel added", fmt.Sprintf("Trigger '%s'", fakeTriggerID), "all members of these channels", "CHANNEL1", "CHANNEL2"},
			Setup: func(t *testing.T, ctx context.Context, clientsMock *shared.ClientsMock, clients *shared.ClientFactory) {
				appSelectTeardown = setupMockAccessAppSelection(installedProdApp)
				// get current access type
				clientsMock.API.On("TriggerPermissionsList", mock.Anything, mock.Anything, mock.Anything).
					Return(types.PermissionNamedEntities, []string{"CHANNEL1"}, nil).Once()
				// display user info for current access
				// clientsMock.API.On("UserInfo", mock.Anything, mock.Anything, "USER1").
				// 	Return(&types.UserInfo{}, nil).Once()
				// add users to named_entities ACL
				clientsMock.API.On("TriggerPermissionsAddEntities", mock.Anything, mock.Anything, fakeTriggerID, "CHANNEL2", "channels").
					Return(nil)
				// get access type from backend to display
				clientsMock.API.On("TriggerPermissionsList", mock.Anything, mock.Anything, mock.Anything).
					Return(types.PermissionNamedEntities, []string{"CHANNEL1", "CHANNEL2"}, nil).Once()
				// display channel info for updated access
				clientsMock.API.On("ChannelsInfo", mock.Anything, mock.Anything, "CHANNEL1").
					Return(&types.ChannelInfo{ID: "CHANNEL1", Name: "Channel One"}, nil).Once()
				clientsMock.API.On("ChannelsInfo", mock.Anything, mock.Anything, "CHANNEL2").
					Return(&types.ChannelInfo{ID: "CHANNEL2", Name: "Channel Two"}, nil).Once()

				clientsMock.AddDefaultMocks()
				err := clients.AppClient().SaveDeployed(ctx, fakeApp)
				require.NoError(t, err, "Cant write apps.json")
			},
			Teardown: func() {
				appSelectTeardown()
			},
		},

		"pass flags to grant access to specific users, channels and workspaces (previous access: named_entities)": {
			CmdArgs:         []string{"--trigger-id", fakeTriggerID, "--users", "user1, user2", "--channels", "channel2", "--workspaces", "team1", "--grant"},
			ExpectedOutputs: []string{"Users added", "Channel added", fmt.Sprintf("Trigger '%s'", fakeTriggerID), "these users", "all members of these channels", "all members of this workspace", "USER1", "USER2", "CHANNEL1", "CHANNEL2", "TEAM1"},
			Setup: func(t *testing.T, ctx context.Context, clientsMock *shared.ClientsMock, clients *shared.ClientFactory) {
				appSelectTeardown = setupMockAccessAppSelection(installedProdApp)
				// get current access type
				clientsMock.API.On("TriggerPermissionsList", mock.Anything, mock.Anything, mock.Anything).
					Return(types.PermissionNamedEntities, []string{"CHANNEL1"}, nil).Once()
				clientsMock.API.On("TriggerPermissionsAddEntities", mock.Anything, mock.Anything, fakeTriggerID, "CHANNEL2", "channels").
					Return(nil)
				clientsMock.API.On("TriggerPermissionsAddEntities", mock.Anything, mock.Anything, fakeTriggerID, "USER1,USER2", "users").
					Return(nil)
				clientsMock.API.On("TriggerPermissionsAddEntities", mock.Anything, mock.Anything, fakeTriggerID, "TEAM1", "workspaces").
					Return(nil)
				// get access type from backend to display
				clientsMock.API.On("TriggerPermissionsList", mock.Anything, mock.Anything, mock.Anything).
					Return(types.PermissionNamedEntities, []string{"USER1", "USER2", "CHANNEL1", "CHANNEL2", "TEAM1"}, nil).Once()
				// display user info for updated access
				clientsMock.API.On("UsersInfo", mock.Anything, mock.Anything, "USER1").
					Return(&types.UserInfo{RealName: "User One", Name: "USER1", Profile: user1Profile}, nil).Once()
				clientsMock.API.On("UsersInfo", mock.Anything, mock.Anything, "USER2").
					Return(&types.UserInfo{RealName: "User Two", Name: "USER2", Profile: user2Profile}, nil).Once()

				// display channel info for updated access
				clientsMock.API.On("ChannelsInfo", mock.Anything, mock.Anything, "CHANNEL1").
					Return(&types.ChannelInfo{ID: "CHANNEL1", Name: "Channel One"}, nil).Once()
				clientsMock.API.On("ChannelsInfo", mock.Anything, mock.Anything, "CHANNEL2").
					Return(&types.ChannelInfo{ID: "CHANNEL2", Name: "Channel Two"}, nil).Once()

				// display workspace info for updated access
				clientsMock.API.On("TeamsInfo", mock.Anything, mock.Anything, "TEAM1").
					Return(&types.TeamInfo{ID: "TEAM1", Name: "Team One"}, nil).Once()

				clientsMock.AddDefaultMocks()
				err := clients.AppClient().SaveDeployed(ctx, fakeApp)
				require.NoError(t, err, "Cant write apps.json")
			},
			Teardown: func() {
				appSelectTeardown()
			},
		},

		"pass flags to revoke access from specific users (previous access: named_entities)": {
			CmdArgs:         []string{"--trigger-id", fakeTriggerID, "--users", "USER2", "--revoke"},
			ExpectedOutputs: []string{fmt.Sprintf("Trigger '%s'", fakeTriggerID), "this user", "USER1"},
			Setup: func(t *testing.T, ctx context.Context, clientsMock *shared.ClientsMock, clients *shared.ClientFactory) {
				appSelectTeardown = setupMockAccessAppSelection(installedProdApp)
				// get current access type
				clientsMock.API.On("TriggerPermissionsList", mock.Anything, mock.Anything, mock.Anything).
					Return(types.PermissionNamedEntities, []string{"USER1", "USER2"}, nil).Once()
				// display user info for current access
				clientsMock.API.On("UserInfo", mock.Anything, mock.Anything, "USER1").
					Return(&types.UserInfo{}, nil).Once()
				// remove users from named_entities ACL
				clientsMock.API.On("TriggerPermissionsRemoveEntities", mock.Anything, mock.Anything, fakeTriggerID, "USER2", "users").
					Return(nil)
				// get access type from backend to display
				clientsMock.API.On("TriggerPermissionsList", mock.Anything, mock.Anything, mock.Anything).
					Return(types.PermissionNamedEntities, []string{"USER1"}, nil).Once()
				// display user info for updated access
				clientsMock.API.On("UsersInfo", mock.Anything, mock.Anything, "USER1").
					Return(&types.UserInfo{RealName: "User One", Name: "USER1", Profile: user1Profile}, nil).Once()

				clientsMock.AddDefaultMocks()
				err := clients.AppClient().SaveDeployed(ctx, fakeApp)
				require.NoError(t, err, "Cant write apps.json")
			},
			Teardown: func() {
				appSelectTeardown()
			},
		},
		"pass flags to revoke access from specific channels (previous access: named_entities)": {
			CmdArgs:         []string{"--trigger-id", fakeTriggerID, "--channels", "CHANNEL2", "--revoke"},
			ExpectedOutputs: []string{fmt.Sprintf("Trigger '%s'", fakeTriggerID), "all members of this channel", "CHANNEL1"},
			Setup: func(t *testing.T, ctx context.Context, clientsMock *shared.ClientsMock, clients *shared.ClientFactory) {
				appSelectTeardown = setupMockAccessAppSelection(installedProdApp)
				// get current access type
				clientsMock.API.On("TriggerPermissionsList", mock.Anything, mock.Anything, mock.Anything).
					Return(types.PermissionNamedEntities, []string{"CHANNEL1", "CHANNEL2"}, nil).Once()
				// remove channel from named_entities ACL
				clientsMock.API.On("TriggerPermissionsRemoveEntities", mock.Anything, mock.Anything, fakeTriggerID, "CHANNEL2", "channels").
					Return(nil)
				// get access type from backend to display
				clientsMock.API.On("TriggerPermissionsList", mock.Anything, mock.Anything, mock.Anything).
					Return(types.PermissionNamedEntities, []string{"CHANNEL1"}, nil).Once()

				// display channel info for updated access
				clientsMock.API.On("ChannelsInfo", mock.Anything, mock.Anything, "CHANNEL1").
					Return(&types.ChannelInfo{ID: "CHANNEL1", Name: "Channel One"}, nil).Once()

				clientsMock.AddDefaultMocks()
				err := clients.AppClient().SaveDeployed(ctx, fakeApp)
				require.NoError(t, err, "Cant write apps.json")
			},
			Teardown: func() {
				appSelectTeardown()
			},
		},

		"pass flags to revoke access from specific workspace (previous access: named_entities)": {
			CmdArgs:         []string{"--trigger-id", fakeTriggerID, "--workspaces", "TEAM2", "--revoke"},
			ExpectedOutputs: []string{fmt.Sprintf("Trigger '%s'", fakeTriggerID), "all members of this workspace", "TEAM1"},
			Setup: func(t *testing.T, ctx context.Context, clientsMock *shared.ClientsMock, clients *shared.ClientFactory) {
				appSelectTeardown = setupMockAccessAppSelection(installedProdApp)
				// get current access type
				clientsMock.API.On("TriggerPermissionsList", mock.Anything, mock.Anything, mock.Anything).
					Return(types.PermissionNamedEntities, []string{"TEAM1", "TEAM2"}, nil).Once()
				// remove workspace from named_entities ACL
				clientsMock.API.On("TriggerPermissionsRemoveEntities", mock.Anything, mock.Anything, fakeTriggerID, "TEAM2", "workspaces").
					Return(nil)
				// get access type from backend to display
				clientsMock.API.On("TriggerPermissionsList", mock.Anything, mock.Anything, mock.Anything).
					Return(types.PermissionNamedEntities, []string{"TEAM1"}, nil).Once()

				// display team info for updated access
				clientsMock.API.On("TeamsInfo", mock.Anything, mock.Anything, "TEAM1").
					Return(&types.TeamInfo{ID: "TEAM1", Name: "Team One"}, nil).Once()

				clientsMock.AddDefaultMocks()
				err := clients.AppClient().SaveDeployed(ctx, fakeApp)
				require.NoError(t, err, "Cant write apps.json")
			},
			Teardown: func() {
				appSelectTeardown()
			},
		},

		"pass flags to revoke access from specific users and channels (previous access: named_entities)": {
			CmdArgs:         []string{"--trigger-id", fakeTriggerID, "--users", "USER2", "--channels", "CHANNEL2", "--revoke"},
			ExpectedOutputs: []string{fmt.Sprintf("Trigger '%s'", fakeTriggerID), "this user", "all members of this channel", "USER1", "CHANNEL1"},
			Setup: func(t *testing.T, ctx context.Context, clientsMock *shared.ClientsMock, clients *shared.ClientFactory) {
				appSelectTeardown = setupMockAccessAppSelection(installedProdApp)
				// get current access type
				clientsMock.API.On("TriggerPermissionsList", mock.Anything, mock.Anything, mock.Anything).
					Return(types.PermissionNamedEntities, []string{"USER1", "USER2", "CHANNEL1", "CHANNEL2"}, nil).Once()
				// remove user from named_entities ACL
				clientsMock.API.On("TriggerPermissionsRemoveEntities", mock.Anything, mock.Anything, fakeTriggerID, "USER2", "users").
					Return(nil)
				// remove channel from named_entities ACL
				clientsMock.API.On("TriggerPermissionsRemoveEntities", mock.Anything, mock.Anything, fakeTriggerID, "CHANNEL2", "channels").
					Return(nil)
				// get access type from backend to display
				clientsMock.API.On("TriggerPermissionsList", mock.Anything, mock.Anything, mock.Anything).
					Return(types.PermissionNamedEntities, []string{"USER1", "CHANNEL1"}, nil).Once()
				clientsMock.API.On("UsersInfo", mock.Anything, mock.Anything, "USER1").
					Return(&types.UserInfo{RealName: "User One", Name: "USER1", Profile: user1Profile}, nil).Once()
				clientsMock.AddDefaultMocks()
				// display channel info for updated access
				clientsMock.API.On("ChannelsInfo", mock.Anything, mock.Anything, "CHANNEL1").
					Return(&types.ChannelInfo{ID: "CHANNEL1", Name: "Channel One"}, nil).Once()
				err := clients.AppClient().SaveDeployed(ctx, fakeApp)
				require.NoError(t, err, "Cant write apps.json")
			},
			Teardown: func() {
				appSelectTeardown()
			},
		},

		"set trigger ID through prompt": {
			CmdArgs:         []string{"--everyone"},
			ExpectedOutputs: []string{fmt.Sprintf("Trigger '%s'", fakeTriggerID), "everyone"},
			Setup: func(t *testing.T, ctx context.Context, clientsMock *shared.ClientsMock, clients *shared.ClientFactory) {
				appSelectTeardown = setupMockAccessAppSelection(installedProdApp)
				// trigger ID prompt lists available triggers, including current access
				clientsMock.API.On("WorkflowsTriggersList", mock.Anything, mock.Anything, mock.Anything).Return(
					[]types.DeployedTrigger{{Name: "Trigger 1", ID: fakeTriggerID, Type: "Shortcut", Workflow: types.TriggerWorkflow{AppID: fakeAppID}}}, "", nil)
				clientsMock.API.On("TriggerPermissionsList", mock.Anything, mock.Anything, mock.Anything).
					Return(types.PermissionEveryone, []string{}, nil).Once()
				// set and display access
				clientsMock.API.On("TriggerPermissionsList", mock.Anything, mock.Anything, mock.Anything).
					Return(types.PermissionEveryone, []string{}, nil).Once()
				clientsMock.API.On("TriggerPermissionsSet", mock.Anything, mock.Anything, mock.Anything, mock.Anything, types.PermissionEveryone, "").
					Return([]string{}, nil)
				clientsMock.API.On("TriggerPermissionsList", mock.Anything, mock.Anything, mock.Anything).
					Return(types.PermissionEveryone, []string{}, nil).Once()

				clientsMock.IO.On("SelectPrompt", mock.Anything, "Choose a trigger:", mock.Anything, iostreams.MatchPromptConfig(iostreams.SelectPromptConfig{
					Flag: clientsMock.Config.Flags.Lookup("trigger-id"),
				})).Return(iostreams.SelectPromptResponse{
					Prompt: true,
					Option: "(Ft012345, TRIGGER_INFO)",
					Index:  0,
				}, nil)

				clientsMock.AddDefaultMocks()
				err := clients.AppClient().SaveDeployed(ctx, fakeApp)
				require.NoError(t, err, "Cant write apps.json")
			},
			Teardown: func() {
				appSelectTeardown()
			},
		},

		"pass the info flag to print the current access without changing it": {
			CmdArgs:         []string{"--trigger-id", fakeTriggerID, "--info"},
			ExpectedOutputs: []string{fmt.Sprintf("Trigger '%s'", fakeTriggerID), "everyone in the workspace"},
			Setup: func(t *testing.T, ctx context.Context, clientsMock *shared.ClientsMock, clients *shared.ClientFactory) {
				appSelectTeardown = setupMockAccessAppSelection(installedProdApp)
				// get access type from backend to display
				clientsMock.API.On("TriggerPermissionsList", mock.Anything, mock.Anything, fakeTriggerID).
					Return(types.PermissionEveryone, []string{}, nil).Once()
				clientsMock.AddDefaultMocks()
				err := clients.AppClient().SaveDeployed(ctx, fakeApp)
				require.NoError(t, err, "Cant write apps.json")
			},
			ExpectedAsserts: func(t *testing.T, ctx context.Context, clientsMock *shared.ClientsMock) {
				clientsMock.API.AssertNotCalled(t, "TriggerPermissionsSet", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything)
			},
			Teardown: func() {
				appSelectTeardown()
			},
		},

		"returns the error when the current access cannot be listed": {
			CmdArgs:              []string{"--trigger-id", fakeTriggerID, "--everyone"},
			ExpectedErrorStrings: []string{"permissions_list_failed"},
			Setup: func(t *testing.T, ctx context.Context, clientsMock *shared.ClientsMock, clients *shared.ClientFactory) {
				appSelectTeardown = setupMockAccessAppSelection(installedProdApp)
				clientsMock.API.On("TriggerPermissionsList", mock.Anything, mock.Anything, fakeTriggerID).
					Return(types.Permission(""), []string{}, slackerror.New("permissions_list_failed")).Once()
				clientsMock.AddDefaultMocks()
				err := clients.AppClient().SaveDeployed(ctx, fakeApp)
				require.NoError(t, err, "Cant write apps.json")
			},
			Teardown: func() {
				appSelectTeardown()
			},
		},

		"returns an error when both the grant and revoke flags are passed": {
			CmdArgs:              []string{"--trigger-id", fakeTriggerID, "--grant", "--revoke"},
			ExpectedErrorStrings: []string{slackerror.ErrMismatchedFlags, "Please specify '--grant' or '--revoke'."},
			Setup: func(t *testing.T, ctx context.Context, clientsMock *shared.ClientsMock, clients *shared.ClientFactory) {
				appSelectTeardown = setupMockAccessAppSelection(installedProdApp)
				clientsMock.API.On("TriggerPermissionsList", mock.Anything, mock.Anything, fakeTriggerID).
					Return(types.PermissionEveryone, []string{}, nil).Once()
				clientsMock.AddDefaultMocks()
				err := clients.AppClient().SaveDeployed(ctx, fakeApp)
				require.NoError(t, err, "Cant write apps.json")
			},
			Teardown: func() {
				appSelectTeardown()
			},
		},

		"returns an error when revoking access from a trigger not set to specific entities": {
			CmdArgs:              []string{"--trigger-id", fakeTriggerID, "--revoke"},
			ExpectedErrorStrings: []string{"Trigger access permission is not set to specific entities"},
			Setup: func(t *testing.T, ctx context.Context, clientsMock *shared.ClientsMock, clients *shared.ClientFactory) {
				appSelectTeardown = setupMockAccessAppSelection(installedProdApp)
				clientsMock.API.On("TriggerPermissionsList", mock.Anything, mock.Anything, fakeTriggerID).
					Return(types.PermissionEveryone, []string{}, nil).Once()
				clientsMock.AddDefaultMocks()
				err := clients.AppClient().SaveDeployed(ctx, fakeApp)
				require.NoError(t, err, "Cant write apps.json")
			},
			Teardown: func() {
				appSelectTeardown()
			},
		},

		"returns the error when setting the access type fails": {
			CmdArgs:              []string{"--trigger-id", fakeTriggerID, "--everyone"},
			ExpectedErrorStrings: []string{"permissions_set_failed"},
			Setup: func(t *testing.T, ctx context.Context, clientsMock *shared.ClientsMock, clients *shared.ClientFactory) {
				appSelectTeardown = setupMockAccessAppSelection(installedProdApp)
				clientsMock.API.On("TriggerPermissionsList", mock.Anything, mock.Anything, fakeTriggerID).
					Return(types.PermissionAppCollaborators, []string{}, nil).Once()
				clientsMock.API.On("TriggerPermissionsSet", mock.Anything, mock.Anything, fakeTriggerID, mock.Anything, types.PermissionEveryone, "").
					Return([]string{}, slackerror.New("permissions_set_failed"))
				clientsMock.AddDefaultMocks()
				err := clients.AppClient().SaveDeployed(ctx, fakeApp)
				require.NoError(t, err, "Cant write apps.json")
			},
			Teardown: func() {
				appSelectTeardown()
			},
		},
	}, func(clients *shared.ClientFactory) *cobra.Command {
		cmd := NewAccessCommand(clients)
		cmd.PreRunE = func(cmd *cobra.Command, args []string) error { return nil }
		return cmd
	})
}

func TestTriggersAccessCommand_AppSelection(t *testing.T) {
	var appSelectTeardown func()
	testutil.TableTestCommand(t, testutil.CommandTests{
		"select an non-installed app": {
			CmdArgs:              []string{"--workflow", "#/workflows/my_workflow"},
			ExpectedErrorStrings: []string{cmdutil.DeployedAppNotInstalledMsg},
			Setup: func(t *testing.T, ctx context.Context, clientsMock *shared.ClientsMock, clients *shared.ClientFactory) {
				clientsMock.AddDefaultMocks()
				err := clients.AppClient().SaveDeployed(ctx, fakeApp)
				require.NoError(t, err, "Cant write apps.json")
				appSelectTeardown = setupMockAccessAppSelection(
					prompts.SelectedApp{Auth: types.SlackAuth{}, App: types.App{}},
				)
			},
			Teardown: func() {
				appSelectTeardown()
			},
		},
	}, func(clients *shared.ClientFactory) *cobra.Command {
		cmd := NewAccessCommand(clients)
		cmd.PreRunE = func(cmd *cobra.Command, args []string) error { return nil }
		return cmd
	})
}

func Test_manageNamedEntities(t *testing.T) {
	accessActionLabels := []string{"grant access", "revoke access", "cancel"}
	grantEntityLabels := []string{"grant a user access", "grant a channel access", "grant a workspace access", "grant an organization access", "cancel"}
	revokeEntityLabels := []string{"revoke a user's access", "revoke a channel's access", "revoke a workspace's access", "revoke an organization's access", "cancel"}
	failSet := func(cm *shared.ClientsMock) {
		cm.IO.On("ConfirmPrompt", mock.Anything, "Include app collaborators?", mock.Anything).Return(false, nil)
		cm.API.On("TriggerPermissionsSet", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything).
			Return([]string{}, slackerror.New("set failed"))
	}
	failAdd := func(cm *shared.ClientsMock) {
		cm.API.On("TriggerPermissionsAddEntities", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything).
			Return(slackerror.New("add failed"))
	}
	failRemove := func(cm *shared.ClientsMock) {
		cm.API.On("TriggerPermissionsRemoveEntities", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything).
			Return(slackerror.New("remove failed"))
	}
	tests := map[string]struct {
		flags             accessCmdFlags
		accessType        types.Permission
		accessList        []string
		setup             func(cm *shared.ClientsMock)
		expectedSet       map[string]string
		expectedAdded     map[string]string
		expectedRemoved   map[string]string
		expectedOutputs   []string
		expectedErrorText string
	}{
		"grants access to a channel": {
			flags:           accessCmdFlags{channels: "c1", grant: true},
			accessType:      types.PermissionNamedEntities,
			accessList:      []string{"U1"},
			expectedAdded:   map[string]string{"channels": "C1"},
			expectedOutputs: []string{"Channel added"},
		},
		"revokes access from several channels": {
			flags:           accessCmdFlags{channels: "C1, C2", revoke: true},
			accessType:      types.PermissionNamedEntities,
			accessList:      []string{"C1", "C2"},
			expectedRemoved: map[string]string{"channels": "C1,C2"},
			expectedOutputs: []string{"Channels removed"},
		},
		"grants access to a workspace": {
			flags:           accessCmdFlags{workspaces: "T1", grant: true},
			accessType:      types.PermissionNamedEntities,
			accessList:      []string{"U1"},
			expectedAdded:   map[string]string{"workspaces": "T1"},
			expectedOutputs: []string{"Workspace added"},
		},
		"revokes access from a workspace": {
			flags:           accessCmdFlags{workspaces: "T1", revoke: true},
			accessType:      types.PermissionNamedEntities,
			accessList:      []string{"T1"},
			expectedRemoved: map[string]string{"workspaces": "T1"},
			expectedOutputs: []string{"Workspace removed"},
		},
		"grants access to an organization": {
			flags:           accessCmdFlags{organizations: "E1", grant: true},
			accessType:      types.PermissionNamedEntities,
			accessList:      []string{"U1"},
			expectedAdded:   map[string]string{"organizations": "E1"},
			expectedOutputs: []string{"Organization added"},
		},
		"revokes access from an organization": {
			flags:           accessCmdFlags{organizations: "E1", revoke: true},
			accessType:      types.PermissionNamedEntities,
			accessList:      []string{"E1"},
			expectedRemoved: map[string]string{"organizations": "E1"},
			expectedOutputs: []string{"Organization removed"},
		},
		"grants access to a channel and a workspace together": {
			flags:           accessCmdFlags{channels: "C1", workspaces: "T1", grant: true},
			accessType:      types.PermissionNamedEntities,
			accessList:      []string{"U1"},
			expectedAdded:   map[string]string{"channels": "C1", "workspaces": "T1"},
			expectedOutputs: []string{"Channel added", "Workspace added"},
		},
		"revokes access from a channel and a workspace together": {
			flags:           accessCmdFlags{channels: "C1", workspaces: "T1", revoke: true},
			accessType:      types.PermissionNamedEntities,
			accessList:      []string{"C1", "T1"},
			expectedRemoved: map[string]string{"channels": "C1", "workspaces": "T1"},
			expectedOutputs: []string{"Channel removed", "Workspace removed"},
		},
		"errors when revoking an organization from an empty access list": {
			flags:             accessCmdFlags{organizations: "E1", revoke: true},
			accessType:        types.PermissionNamedEntities,
			expectedErrorText: "Access list is empty",
		},
		"errors when revoking a channel before any named entity has access": {
			flags:             accessCmdFlags{channels: "C1", revoke: true},
			accessType:        types.PermissionEveryone,
			expectedErrorText: "Grant a channel access first",
		},
		"errors when revoking several entities before any named entity has access": {
			flags:             accessCmdFlags{channels: "C1", workspaces: "T1", revoke: true},
			accessType:        types.PermissionAppCollaborators,
			expectedErrorText: "Grant an entity access first",
		},
		"grants access to users chosen in the prompts": {
			accessType: types.PermissionEveryone,
			setup: func(cm *shared.ClientsMock) {
				cm.IO.On("SelectPrompt", mock.Anything, "Choose an action", accessActionLabels, mock.Anything).
					Return(iostreams.SelectPromptResponse{Prompt: true, Index: 0}, nil)
				cm.IO.On("SelectPrompt", mock.Anything, "Choose an action", grantEntityLabels, mock.Anything).
					Return(iostreams.SelectPromptResponse{Prompt: true, Index: 0}, nil)
				cm.IO.On("ConfirmPrompt", mock.Anything, "Include app collaborators?", mock.Anything).Return(false, nil)
				cm.IO.On("InputPrompt", mock.Anything, mock.Anything, mock.Anything).Return("u1, u2", nil)
			},
			expectedSet:     map[string]string{"users": "U1,U2"},
			expectedOutputs: []string{"can be found and run by", "Users added"},
		},
		"revokes access from a channel chosen in the prompts": {
			accessType: types.PermissionNamedEntities,
			accessList: []string{"C1"},
			setup: func(cm *shared.ClientsMock) {
				cm.IO.On("SelectPrompt", mock.Anything, "Choose an action", accessActionLabels, mock.Anything).
					Return(iostreams.SelectPromptResponse{Prompt: true, Index: 1}, nil)
				cm.IO.On("SelectPrompt", mock.Anything, "Choose an action", revokeEntityLabels, mock.Anything).
					Return(iostreams.SelectPromptResponse{Prompt: true, Index: 1}, nil)
				cm.IO.On("InputPrompt", mock.Anything, mock.Anything, mock.Anything).Return("c1", nil)
				cm.API.On("ChannelsInfo", mock.Anything, "xoxp-example", "C1").Return(&types.ChannelInfo{ID: "C1", Name: "general"}, nil)
			},
			expectedRemoved: map[string]string{"channels": "C1"},
			expectedOutputs: []string{"#general", "Channel removed"},
		},
		"stops when cancel is chosen in the action prompt": {
			accessType: types.PermissionEveryone,
			setup: func(cm *shared.ClientsMock) {
				cm.IO.On("SelectPrompt", mock.Anything, "Choose an action", accessActionLabels, mock.Anything).
					Return(iostreams.SelectPromptResponse{Prompt: true, Index: 2}, nil)
			},
		},
		"returns the error from the action prompt": {
			accessType: types.PermissionEveryone,
			setup: func(cm *shared.ClientsMock) {
				cm.IO.On("SelectPrompt", mock.Anything, "Choose an action", accessActionLabels, mock.Anything).
					Return(iostreams.SelectPromptResponse{}, slackerror.New("prompt failed"))
			},
			expectedErrorText: "prompt failed",
		},
		"prompts to grant or revoke when only a workspace flag is set": {
			flags:      accessCmdFlags{workspaces: "T1"},
			accessType: types.PermissionAppCollaborators,
			setup: func(cm *shared.ClientsMock) {
				cm.IO.On("SelectPrompt", mock.Anything, "Choose an action", accessActionLabels, mock.Anything).
					Return(iostreams.SelectPromptResponse{Prompt: true, Index: 0}, nil)
				cm.IO.On("ConfirmPrompt", mock.Anything, "Include app collaborators?", mock.Anything).Return(false, nil)
			},
			expectedSet:     map[string]string{"workspaces": "T1"},
			expectedOutputs: []string{"Workspace added"},
		},
		"adds app collaborators before granting a user access": {
			flags:      accessCmdFlags{users: "U1", grant: true},
			accessType: types.PermissionEveryone,
			setup: func(cm *shared.ClientsMock) {
				cm.IO.On("ConfirmPrompt", mock.Anything, "Include app collaborators?", mock.Anything).Return(true, nil)
				cm.API.On("ListCollaborators", mock.Anything, "xoxp-example", "").
					Return([]types.SlackUser{{ID: "U2"}, {ID: "U3"}}, nil)
			},
			expectedSet:     map[string]string{"users": "U2,U3"},
			expectedAdded:   map[string]string{"users": "U1"},
			expectedOutputs: []string{"App collaborators added", "User added"},
		},
		"revokes access from a user named in a flag after revoke is chosen in the action prompt": {
			flags:      accessCmdFlags{users: "U1"},
			accessType: types.PermissionNamedEntities,
			accessList: []string{"U1"},
			setup: func(cm *shared.ClientsMock) {
				cm.IO.On("SelectPrompt", mock.Anything, "Choose an action", accessActionLabels, mock.Anything).
					Return(iostreams.SelectPromptResponse{Prompt: true, Index: 1}, nil)
			},
			expectedRemoved: map[string]string{"users": "U1"},
			expectedOutputs: []string{"User removed"},
		},
		"errors when revoking a user from an empty access list": {
			flags:             accessCmdFlags{users: "U1", revoke: true},
			accessType:        types.PermissionNamedEntities,
			expectedErrorText: "Access list is empty",
		},
		"errors when revoking a user before any named entity has access": {
			flags:             accessCmdFlags{users: "U1", revoke: true},
			accessType:        types.PermissionEveryone,
			expectedErrorText: "Grant a user access first",
		},
		"errors when revoking a channel from an empty access list": {
			flags:             accessCmdFlags{channels: "C1", revoke: true},
			accessType:        types.PermissionNamedEntities,
			expectedErrorText: "Access list is empty",
		},
		"errors when revoking a workspace from an empty access list": {
			flags:             accessCmdFlags{workspaces: "T1", revoke: true},
			accessType:        types.PermissionNamedEntities,
			expectedErrorText: "Access list is empty",
		},
		"errors when revoking a workspace before any named entity has access": {
			flags:             accessCmdFlags{workspaces: "T1", revoke: true},
			accessType:        types.PermissionEveryone,
			expectedErrorText: "Grant a workspace access first",
		},
		"errors when revoking an organization before any named entity has access": {
			flags:             accessCmdFlags{organizations: "E1", revoke: true},
			accessType:        types.PermissionEveryone,
			expectedErrorText: "Grant an organization access first",
		},
		"adds app collaborators before granting a channel access": {
			flags:      accessCmdFlags{channels: "C1", grant: true},
			accessType: types.PermissionEveryone,
			setup: func(cm *shared.ClientsMock) {
				cm.IO.On("ConfirmPrompt", mock.Anything, "Include app collaborators?", mock.Anything).Return(true, nil)
				cm.API.On("ListCollaborators", mock.Anything, "xoxp-example", "").
					Return([]types.SlackUser{{ID: "U2"}}, nil)
			},
			expectedSet:     map[string]string{"users": "U2"},
			expectedAdded:   map[string]string{"channels": "C1"},
			expectedOutputs: []string{"App collaborator added", "Channel added"},
		},
		"adds app collaborators before granting an organization access": {
			flags:      accessCmdFlags{organizations: "E1", grant: true},
			accessType: types.PermissionEveryone,
			setup: func(cm *shared.ClientsMock) {
				cm.IO.On("ConfirmPrompt", mock.Anything, "Include app collaborators?", mock.Anything).Return(true, nil)
				cm.API.On("ListCollaborators", mock.Anything, "xoxp-example", "").
					Return([]types.SlackUser{{ID: "U2"}}, nil)
			},
			expectedSet:     map[string]string{"users": "U2"},
			expectedAdded:   map[string]string{"organizations": "E1"},
			expectedOutputs: []string{"App collaborator added", "Organization added"},
		},
		"grants access to an organization before any named entity has access": {
			flags:      accessCmdFlags{organizations: "E1", grant: true},
			accessType: types.PermissionEveryone,
			setup: func(cm *shared.ClientsMock) {
				cm.IO.On("ConfirmPrompt", mock.Anything, "Include app collaborators?", mock.Anything).Return(false, nil)
			},
			expectedSet:     map[string]string{"organizations": "E1"},
			expectedOutputs: []string{"Organization added"},
		},
		"grants access to a workspace chosen in the prompts": {
			accessType: types.PermissionEveryone,
			setup: func(cm *shared.ClientsMock) {
				cm.IO.On("SelectPrompt", mock.Anything, "Choose an action", accessActionLabels, mock.Anything).
					Return(iostreams.SelectPromptResponse{Prompt: true, Index: 0}, nil)
				cm.IO.On("SelectPrompt", mock.Anything, "Choose an action", grantEntityLabels, mock.Anything).
					Return(iostreams.SelectPromptResponse{Prompt: true, Index: 2}, nil)
				cm.IO.On("ConfirmPrompt", mock.Anything, "Include app collaborators?", mock.Anything).Return(false, nil)
				cm.IO.On("InputPrompt", mock.Anything, mock.Anything, mock.Anything).Return("t1", nil)
			},
			expectedSet:     map[string]string{"workspaces": "T1"},
			expectedOutputs: []string{"Workspace added"},
		},
		"grants access to an organization chosen in the prompts": {
			accessType: types.PermissionEveryone,
			setup: func(cm *shared.ClientsMock) {
				cm.IO.On("SelectPrompt", mock.Anything, "Choose an action", accessActionLabels, mock.Anything).
					Return(iostreams.SelectPromptResponse{Prompt: true, Index: 0}, nil)
				cm.IO.On("SelectPrompt", mock.Anything, "Choose an action", grantEntityLabels, mock.Anything).
					Return(iostreams.SelectPromptResponse{Prompt: true, Index: 3}, nil)
				cm.IO.On("ConfirmPrompt", mock.Anything, "Include app collaborators?", mock.Anything).Return(false, nil)
				cm.IO.On("InputPrompt", mock.Anything, mock.Anything, mock.Anything).Return("e1", nil)
			},
			expectedSet:     map[string]string{"organizations": "E1"},
			expectedOutputs: []string{"Organization added"},
		},
		"stops when cancel is chosen in the entity prompt": {
			accessType: types.PermissionEveryone,
			setup: func(cm *shared.ClientsMock) {
				cm.IO.On("SelectPrompt", mock.Anything, "Choose an action", accessActionLabels, mock.Anything).
					Return(iostreams.SelectPromptResponse{Prompt: true, Index: 0}, nil)
				cm.IO.On("SelectPrompt", mock.Anything, "Choose an action", grantEntityLabels, mock.Anything).
					Return(iostreams.SelectPromptResponse{Prompt: true, Index: 4}, nil)
			},
		},
		"returns the error from the entity prompt": {
			accessType: types.PermissionEveryone,
			setup: func(cm *shared.ClientsMock) {
				cm.IO.On("SelectPrompt", mock.Anything, "Choose an action", accessActionLabels, mock.Anything).
					Return(iostreams.SelectPromptResponse{Prompt: true, Index: 1}, nil)
				cm.IO.On("SelectPrompt", mock.Anything, "Choose an action", revokeEntityLabels, mock.Anything).
					Return(iostreams.SelectPromptResponse{}, slackerror.New("prompt failed"))
			},
			expectedErrorText: "prompt failed",
		},
		"returns the error when setting a user as the only access fails": {
			flags:             accessCmdFlags{users: "U1", grant: true},
			accessType:        types.PermissionEveryone,
			setup:             failSet,
			expectedErrorText: "set failed",
		},
		"returns the error when adding a user to the access list fails": {
			flags:             accessCmdFlags{users: "U1", grant: true},
			accessType:        types.PermissionNamedEntities,
			setup:             failAdd,
			expectedErrorText: "add failed",
		},
		"returns the error when removing a user from the access list fails": {
			flags:             accessCmdFlags{users: "U1", revoke: true},
			accessType:        types.PermissionNamedEntities,
			accessList:        []string{"U1"},
			setup:             failRemove,
			expectedErrorText: "remove failed",
		},
		"returns the error when setting a channel as the only access fails": {
			flags:             accessCmdFlags{channels: "C1", grant: true},
			accessType:        types.PermissionEveryone,
			setup:             failSet,
			expectedErrorText: "set failed",
		},
		"returns the error when adding a channel to the access list fails": {
			flags:             accessCmdFlags{channels: "C1", grant: true},
			accessType:        types.PermissionNamedEntities,
			setup:             failAdd,
			expectedErrorText: "add failed",
		},
		"returns the error when removing a channel from the access list fails": {
			flags:             accessCmdFlags{channels: "C1", revoke: true},
			accessType:        types.PermissionNamedEntities,
			accessList:        []string{"C1"},
			setup:             failRemove,
			expectedErrorText: "remove failed",
		},
		"returns the error when setting a workspace as the only access fails": {
			flags:             accessCmdFlags{workspaces: "T1", grant: true},
			accessType:        types.PermissionEveryone,
			setup:             failSet,
			expectedErrorText: "set failed",
		},
		"returns the error when adding a workspace to the access list fails": {
			flags:             accessCmdFlags{workspaces: "T1", grant: true},
			accessType:        types.PermissionNamedEntities,
			setup:             failAdd,
			expectedErrorText: "add failed",
		},
		"returns the error when removing a workspace from the access list fails": {
			flags:             accessCmdFlags{workspaces: "T1", revoke: true},
			accessType:        types.PermissionNamedEntities,
			accessList:        []string{"T1"},
			setup:             failRemove,
			expectedErrorText: "remove failed",
		},
		"returns the error when setting an organization as the only access fails": {
			flags:             accessCmdFlags{organizations: "E1", grant: true},
			accessType:        types.PermissionEveryone,
			setup:             failSet,
			expectedErrorText: "set failed",
		},
		"returns the error when adding an organization to the access list fails": {
			flags:             accessCmdFlags{organizations: "E1", grant: true},
			accessType:        types.PermissionNamedEntities,
			setup:             failAdd,
			expectedErrorText: "add failed",
		},
		"returns the error when removing an organization from the access list fails": {
			flags:             accessCmdFlags{organizations: "E1", revoke: true},
			accessType:        types.PermissionNamedEntities,
			accessList:        []string{"E1"},
			setup:             failRemove,
			expectedErrorText: "remove failed",
		},
		"returns the error when setting several entities as the only access fails": {
			flags:             accessCmdFlags{users: "U1", channels: "C1", grant: true},
			accessType:        types.PermissionEveryone,
			setup:             failSet,
			expectedErrorText: "set failed",
		},
		"returns the error when adding several entities to the access list fails": {
			flags:             accessCmdFlags{users: "U1", channels: "C1", grant: true},
			accessType:        types.PermissionNamedEntities,
			setup:             failAdd,
			expectedErrorText: "add failed",
		},
		"returns the error when removing several entities from the access list fails": {
			flags:             accessCmdFlags{users: "U1", channels: "C1", revoke: true},
			accessType:        types.PermissionNamedEntities,
			accessList:        []string{"U1", "C1"},
			setup:             failRemove,
			expectedErrorText: "remove failed",
		},
		"errors when revoking several entities from an empty access list": {
			flags:             accessCmdFlags{users: "U1", channels: "C1", revoke: true},
			accessType:        types.PermissionNamedEntities,
			expectedErrorText: "Access list is empty",
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := slackcontext.MockContext(t.Context())
			clientsMock := shared.NewClientsMock()
			if tc.setup != nil {
				tc.setup(clientsMock)
			}
			for entityType, entities := range tc.expectedSet {
				clientsMock.API.On("TriggerPermissionsSet", mock.Anything, "xoxp-example", "Ft123", entities, types.PermissionNamedEntities, entityType).Return([]string{}, nil).Once()
			}
			for entityType, entities := range tc.expectedAdded {
				clientsMock.API.On("TriggerPermissionsAddEntities", mock.Anything, "xoxp-example", "Ft123", entities, entityType).Return(nil).Once()
			}
			for entityType, entities := range tc.expectedRemoved {
				clientsMock.API.On("TriggerPermissionsRemoveEntities", mock.Anything, "xoxp-example", "Ft123", entities, entityType).Return(nil).Once()
			}
			clientsMock.AddDefaultMocks()
			clients := shared.NewClientFactory(clientsMock.MockClientFactory())
			cmd := &cobra.Command{}
			cmd.SetContext(ctx)
			accessFlags = tc.flags
			accessFlags.triggerID = "Ft123"
			defer func() { accessFlags = accessCmdFlags{} }()

			err := manageNamedEntities(cmd, clients, "xoxp-example", types.App{}, tc.accessType, tc.accessList)
			if tc.expectedErrorText != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tc.expectedErrorText)
				return
			}
			require.NoError(t, err)
			for entityType, entities := range tc.expectedSet {
				clientsMock.API.AssertCalled(t, "TriggerPermissionsSet", mock.Anything, "xoxp-example", "Ft123", entities, types.PermissionNamedEntities, entityType)
			}
			for entityType, entities := range tc.expectedAdded {
				clientsMock.API.AssertCalled(t, "TriggerPermissionsAddEntities", mock.Anything, "xoxp-example", "Ft123", entities, entityType)
			}
			for entityType, entities := range tc.expectedRemoved {
				clientsMock.API.AssertCalled(t, "TriggerPermissionsRemoveEntities", mock.Anything, "xoxp-example", "Ft123", entities, entityType)
			}
			output := clientsMock.GetStdoutOutput()
			for _, expected := range tc.expectedOutputs {
				assert.Contains(t, output, expected)
			}
		})
	}
}

func Test_printCurrentAuthorizedEntities(t *testing.T) {
	tests := map[string]struct {
		accessType      types.Permission
		accessList      []string
		usersInfoErr    error
		expectedOutputs []string
		expectedErr     error
	}{
		"prints that everyone in the workspace can run the trigger": {
			accessType:      types.PermissionEveryone,
			expectedOutputs: []string{"Trigger 'Ft123' can be found and run by everyone in the workspace"},
		},
		"prints each app collaborator with access": {
			accessType:      types.PermissionAppCollaborators,
			accessList:      []string{"U123"},
			expectedOutputs: []string{"Access is currently granted to app collaborator:", "Alice", "@alice", "U123"},
		},
		"prints nobody when no named entities have access": {
			accessType:      types.PermissionNamedEntities,
			expectedOutputs: []string{"Access is currently granted:", "nobody"},
		},
		"returns the error when looking up an app collaborator fails": {
			accessType:   types.PermissionAppCollaborators,
			accessList:   []string{"U123"},
			usersInfoErr: slackerror.New(slackerror.ErrHTTPRequestFailed),
			expectedErr:  slackerror.New(slackerror.ErrHTTPRequestFailed),
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := slackcontext.MockContext(t.Context())
			clientsMock := shared.NewClientsMock()
			clientsMock.API.On("UsersInfo", mock.Anything, "xoxp-example", "U123").
				Return(&types.UserInfo{ID: "U123", RealName: "Alice", Profile: types.UserProfile{DisplayName: "alice"}}, tc.usersInfoErr)
			clientsMock.AddDefaultMocks()
			clients := shared.NewClientFactory(clientsMock.MockClientFactory())
			cmd := &cobra.Command{}
			cmd.SetContext(ctx)
			cmd.SetOut(&bytes.Buffer{})
			accessFlags.triggerID = "Ft123"
			defer func() { accessFlags.triggerID = "" }()

			err := printCurrentAuthorizedEntities(cmd, clients, "xoxp-example", types.App{}, tc.accessList, tc.accessType)
			assert.Equal(t, tc.expectedErr, err)
			output := clientsMock.GetStdoutOutput()
			for _, expected := range tc.expectedOutputs {
				assert.Contains(t, output, expected)
			}
		})
	}
}

func Test_printNamedEntitiesHelper(t *testing.T) {
	tests := map[string]struct {
		accessList      []string
		action          string
		usersInfoErr    error
		channelsInfoErr error
		teamsInfoErr    error
		expectedOutputs []string
		expectedErr     error
	}{
		"prints nobody for the trigger when the list action has no named entities": {
			action:          "list",
			expectedOutputs: []string{"Trigger 'Ft123' can be found and run by:", "nobody"},
		},
		"prints each kind of named entity for the list action": {
			accessList: []string{"U123", "C123", "T123", "E123"},
			action:     "list",
			expectedOutputs: []string{
				"Trigger 'Ft123' can be found and run by this user:", "Alice", "@alice", "U123",
				"Trigger 'Ft123' can be found and run by all members of this channel:", "#general", "C123",
				"Trigger 'Ft123' can be found and run by all members of this workspace:", "Acme", "T123",
				"Trigger 'Ft123' can be found and run by all members of this organization:", "Acme Org", "E123",
			},
		},
		"prints the users and organizations with access for the manage action": {
			accessList: []string{"U123", "E123"},
			action:     "manage",
			expectedOutputs: []string{
				"Access is currently granted to this user:", "Alice",
				"Access is currently granted to all members of this organization:", "Acme Org",
			},
		},
		"returns the error when looking up a user fails": {
			accessList:   []string{"U123"},
			action:       "list",
			usersInfoErr: slackerror.New(slackerror.ErrHTTPRequestFailed),
			expectedErr:  slackerror.New(slackerror.ErrHTTPRequestFailed),
		},
		"returns the error when looking up a channel fails": {
			accessList:      []string{"C123"},
			action:          "list",
			channelsInfoErr: slackerror.New(slackerror.ErrHTTPRequestFailed),
			expectedErr:     slackerror.New(slackerror.ErrHTTPRequestFailed),
		},
		"returns the error when looking up a workspace fails": {
			accessList:   []string{"T123"},
			action:       "list",
			teamsInfoErr: slackerror.New(slackerror.ErrHTTPRequestFailed),
			expectedErr:  slackerror.New(slackerror.ErrHTTPRequestFailed),
		},
		"returns the error when looking up an organization fails": {
			accessList:   []string{"E123"},
			action:       "list",
			teamsInfoErr: slackerror.New(slackerror.ErrHTTPRequestFailed),
			expectedErr:  slackerror.New(slackerror.ErrHTTPRequestFailed),
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := slackcontext.MockContext(t.Context())
			clientsMock := shared.NewClientsMock()
			clientsMock.API.On("UsersInfo", mock.Anything, "xoxp-example", "U123").
				Return(&types.UserInfo{ID: "U123", RealName: "Alice", Profile: types.UserProfile{DisplayName: "alice"}}, tc.usersInfoErr)
			clientsMock.API.On("ChannelsInfo", mock.Anything, "xoxp-example", "C123").
				Return(&types.ChannelInfo{ID: "C123", Name: "general"}, tc.channelsInfoErr)
			clientsMock.API.On("TeamsInfo", mock.Anything, "xoxp-example", "T123").
				Return(&types.TeamInfo{ID: "T123", Name: "Acme"}, tc.teamsInfoErr)
			clientsMock.API.On("TeamsInfo", mock.Anything, "xoxp-example", "E123").
				Return(&types.TeamInfo{ID: "E123", Name: "Acme Org"}, tc.teamsInfoErr)
			clientsMock.AddDefaultMocks()
			clients := shared.NewClientFactory(clientsMock.MockClientFactory())
			cmd := &cobra.Command{}
			cmd.SetContext(ctx)
			cmd.SetOut(&bytes.Buffer{})
			accessFlags.triggerID = "Ft123"
			defer func() { accessFlags.triggerID = "" }()

			err := printNamedEntitiesHelper(cmd, clients, "xoxp-example", tc.accessList, tc.action)
			assert.Equal(t, tc.expectedErr, err)
			output := clientsMock.GetStdoutOutput()
			for _, expected := range tc.expectedOutputs {
				assert.Contains(t, output, expected)
			}
		})
	}
}

func Test_promptForAccessType(t *testing.T) {
	tests := map[string]struct {
		changedFlags       []string
		currentAccessType  types.Permission
		selection          iostreams.SelectPromptResponse
		selectErr          error
		expectedPermission types.Permission
		expectedErr        error
	}{
		"returns the current access type when it is chosen in the prompt": {
			currentAccessType:  types.PermissionAppCollaborators,
			selection:          iostreams.SelectPromptResponse{Prompt: true, Index: 0},
			expectedPermission: types.PermissionAppCollaborators,
		},
		"returns named entities when a named entity flag is set": {
			changedFlags:       []string{"users"},
			currentAccessType:  types.PermissionEveryone,
			selection:          iostreams.SelectPromptResponse{Flag: true},
			expectedPermission: types.PermissionNamedEntities,
		},
		"returns app collaborators when the app collaborators flag is set": {
			changedFlags:       []string{"app-collaborators"},
			currentAccessType:  types.PermissionEveryone,
			selection:          iostreams.SelectPromptResponse{Flag: true},
			expectedPermission: types.PermissionAppCollaborators,
		},
		"returns everyone when the everyone flag is set": {
			changedFlags:       []string{"everyone"},
			currentAccessType:  types.PermissionAppCollaborators,
			selection:          iostreams.SelectPromptResponse{Flag: true},
			expectedPermission: types.PermissionEveryone,
		},
		"returns named entities when named entity flags are mixed with each other": {
			changedFlags:       []string{"channels", "users"},
			currentAccessType:  types.PermissionEveryone,
			selectErr:          slackerror.New(slackerror.ErrMismatchedFlags),
			expectedPermission: types.PermissionNamedEntities,
		},
		"returns the error when the prompt fails": {
			currentAccessType: types.PermissionEveryone,
			selectErr:         slackerror.New(slackerror.ErrPrompt),
			expectedErr:       slackerror.New(slackerror.ErrPrompt),
		},
		"returns no access type when neither a flag nor the prompt made a choice": {
			currentAccessType: types.PermissionEveryone,
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := slackcontext.MockContext(t.Context())
			clientsMock := shared.NewClientsMock()
			for _, flag := range []string{"channels", "organizations", "users", "workspaces"} {
				clientsMock.Config.Flags.String(flag, "", "mock "+flag+" flag")
			}
			clientsMock.Config.Flags.Bool("app-collaborators", false, "mock app-collaborators flag")
			clientsMock.Config.Flags.Bool("everyone", false, "mock everyone flag")
			for _, flag := range tc.changedFlags {
				clientsMock.Config.Flags.Lookup(flag).Changed = true
			}
			clientsMock.IO.On("SelectPrompt", mock.Anything, "Who can find and run this trigger?", mock.Anything, mock.Anything).
				Return(tc.selection, tc.selectErr)
			clientsMock.AddDefaultMocks()
			clients := shared.NewClientFactory(clientsMock.MockClientFactory())

			permission, err := promptForAccessType(ctx, clients, "xoxp-example", tc.currentAccessType)
			assert.Equal(t, tc.expectedErr, err)
			assert.Equal(t, tc.expectedPermission, permission)
		})
	}
}

func setupMockAccessAppSelection(selectedApp prompts.SelectedApp) func() {
	appSelectMock := prompts.NewAppSelectMock()
	var originalPromptFunc = accessAppSelectPromptFunc
	accessAppSelectPromptFunc = appSelectMock.AppSelectPrompt
	appSelectMock.On("AppSelectPrompt", mock.Anything, mock.Anything, prompts.ShowAllEnvironments, prompts.ShowInstalledAppsOnly).Return(selectedApp, nil)
	return func() {
		accessAppSelectPromptFunc = originalPromptFunc
	}
}
