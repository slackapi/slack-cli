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
	"errors"
	"strings"
	"testing"

	"github.com/slackapi/slack-cli/internal/hooks"
	"github.com/slackapi/slack-cli/internal/shared"
	"github.com/slackapi/slack-cli/internal/shared/types"
	"github.com/slackapi/slack-cli/internal/slackcontext"
	"github.com/slackapi/slack-cli/test/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

func TestTriggersCommand(t *testing.T) {
	// Create mocks
	ctx := slackcontext.MockContext(t.Context())
	clientsMock := shared.NewClientsMock()

	// Create clients that is mocked for testing
	clients := shared.NewClientFactory(clientsMock.MockClientFactory(), func(clients *shared.ClientFactory) {
		clients.SDKConfig = hooks.NewSDKConfigMock()
	})

	// App Selector mock
	appSelectTeardown := setupMockListAppSelection(installedProdApp)
	defer appSelectTeardown()

	// Create the command
	cmd := NewCommand(clients)
	testutil.MockCmdIO(clients.IO, cmd)

	clientsMock.API.On("WorkflowsTriggersList", mock.Anything, mock.Anything, mock.Anything).Return([]types.DeployedTrigger{}, "", nil)

	err := cmd.ExecuteContext(ctx)
	if err != nil {
		assert.Fail(t, "cmd.Execute had unexpected error")
	}

	clientsMock.API.AssertCalled(t, "WorkflowsTriggersList", mock.Anything, mock.Anything, mock.Anything)

}

func Test_sprintTrigger(t *testing.T) {
	tests := map[string]struct {
		trigger           types.DeployedTrigger
		singleTriggerInfo bool
		setup             func(cm *shared.ClientsMock)
		expectedOutputs   []string
		expectedErr       error
	}{
		"shows collaborators and each kind of named entity for a single trigger": {
			trigger: types.DeployedTrigger{
				ID:          "Ft001",
				Name:        "Greeting",
				Type:        "webhook",
				DateCreated: 1700000000,
				DateUpdated: 1700000100,
				Webhook:     "https://hooks.slack.com/triggers/T001/123",
			},
			singleTriggerInfo: true,
			setup: func(cm *shared.ClientsMock) {
				cm.API.On("ListCollaborators", mock.Anything, mock.Anything, mock.Anything).
					Return([]types.SlackUser{{ID: "U001"}}, nil)
				cm.API.On("UsersInfo", mock.Anything, mock.Anything, "U001").
					Return(&types.UserInfo{ID: "U001", RealName: "Ada Lovelace", Profile: types.UserProfile{DisplayName: "ada"}}, nil)
				cm.API.On("TriggerPermissionsList", mock.Anything, mock.Anything, "Ft001").
					Return(types.PermissionNamedEntities, []string{"U001", "C001", "T001", "E001"}, nil)
				cm.API.On("ChannelsInfo", mock.Anything, mock.Anything, "C001").
					Return(&types.ChannelInfo{ID: "C001", Name: "general"}, nil)
				cm.API.On("TeamsInfo", mock.Anything, mock.Anything, "T001").
					Return(&types.TeamInfo{ID: "T001", Name: "Workspace One"}, nil)
				cm.API.On("TeamsInfo", mock.Anything, mock.Anything, "E001").
					Return(&types.TeamInfo{ID: "E001", Name: "Org One"}, nil)
			},
			expectedOutputs: []string{
				"Greeting",
				"Updated:",
				"Collaborators:",
				"Ada Lovelace",
				"#general",
				"members of workspace",
				"Workspace One",
				"members of organization",
				"Org One",
				"https://hooks.slack.com/triggers/T001/123",
			},
		},
		"shows the app collaborators who can use a single trigger": {
			trigger:           types.DeployedTrigger{ID: "Ft002", Type: "shortcut"},
			singleTriggerInfo: true,
			setup: func(cm *shared.ClientsMock) {
				cm.API.On("ListCollaborators", mock.Anything, mock.Anything, mock.Anything).
					Return([]types.SlackUser{}, nil)
				cm.API.On("TriggerPermissionsList", mock.Anything, mock.Anything, "Ft002").
					Return(types.PermissionAppCollaborators, []string{"U002"}, nil)
				cm.API.On("UsersInfo", mock.Anything, mock.Anything, "U002").
					Return(&types.UserInfo{ID: "U002", RealName: "Grace Hopper", Profile: types.UserProfile{DisplayName: "grace"}}, nil)
			},
			expectedOutputs: []string{"Trigger ID: Ft002", "Can be found and used by:", "Grace Hopper", "@grace"},
		},
		"shows nobody when a single trigger has an empty access list": {
			trigger:           types.DeployedTrigger{ID: "Ft003", Type: "shortcut"},
			singleTriggerInfo: true,
			setup: func(cm *shared.ClientsMock) {
				cm.API.On("ListCollaborators", mock.Anything, mock.Anything, mock.Anything).
					Return([]types.SlackUser{}, nil)
				cm.API.On("TriggerPermissionsList", mock.Anything, mock.Anything, "Ft003").
					Return(types.PermissionNamedEntities, []string{}, nil)
			},
			expectedOutputs: []string{"nobody"},
		},
		"returns the error when listing collaborators fails": {
			trigger: types.DeployedTrigger{ID: "Ft004", Type: "shortcut"},
			setup: func(cm *shared.ClientsMock) {
				cm.API.On("ListCollaborators", mock.Anything, mock.Anything, mock.Anything).
					Return([]types.SlackUser{}, errors.New("collaborators_error"))
			},
			expectedErr: errors.New("collaborators_error"),
		},
		"returns the error when looking up a collaborator fails": {
			trigger: types.DeployedTrigger{ID: "Ft005", Type: "shortcut"},
			setup: func(cm *shared.ClientsMock) {
				cm.API.On("ListCollaborators", mock.Anything, mock.Anything, mock.Anything).
					Return([]types.SlackUser{{ID: "U005"}}, nil)
				cm.API.On("UsersInfo", mock.Anything, mock.Anything, "U005").
					Return(&types.UserInfo{}, errors.New("user_not_found"))
			},
			expectedErr: errors.New("user_not_found"),
		},
		"returns the error when listing trigger permissions fails": {
			trigger: types.DeployedTrigger{ID: "Ft006", Type: "shortcut"},
			setup: func(cm *shared.ClientsMock) {
				cm.API.On("ListCollaborators", mock.Anything, mock.Anything, mock.Anything).
					Return([]types.SlackUser{}, nil)
				cm.API.On("TriggerPermissionsList", mock.Anything, mock.Anything, "Ft006").
					Return(types.PermissionEveryone, []string{}, errors.New("permissions_error"))
			},
			expectedErr: errors.New("permissions_error"),
		},
		"returns the error when looking up a named channel fails": {
			trigger:           types.DeployedTrigger{ID: "Ft007", Type: "shortcut"},
			singleTriggerInfo: true,
			setup: func(cm *shared.ClientsMock) {
				cm.API.On("ListCollaborators", mock.Anything, mock.Anything, mock.Anything).
					Return([]types.SlackUser{}, nil)
				cm.API.On("TriggerPermissionsList", mock.Anything, mock.Anything, "Ft007").
					Return(types.PermissionNamedEntities, []string{"C007"}, nil)
				cm.API.On("ChannelsInfo", mock.Anything, mock.Anything, "C007").
					Return(&types.ChannelInfo{}, errors.New("channel_not_found"))
			},
			expectedErr: errors.New("channel_not_found"),
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := slackcontext.MockContext(t.Context())
			clientsMock := shared.NewClientsMock()
			tc.setup(clientsMock)
			clientsMock.AddDefaultMocks()
			clients := shared.NewClientFactory(clientsMock.MockClientFactory())

			text, err := sprintTrigger(ctx, tc.trigger, clients, tc.singleTriggerInfo, types.App{AppID: "A001"})
			if tc.expectedErr != nil {
				assert.Equal(t, tc.expectedErr, err)
				assert.Empty(t, text)
				return
			}
			assert.NoError(t, err)
			output := strings.Join(text, "\n")
			for _, expected := range tc.expectedOutputs {
				assert.Contains(t, output, expected)
			}
		})
	}
}

func Test_sprintTriggers(t *testing.T) {
	tests := map[string]struct {
		triggers        []types.DeployedTrigger
		setup           func(cm *shared.ClientsMock)
		expectedOutputs []string
		expectedErr     error
	}{
		"groups triggers by type and lists each group oldest first": {
			triggers: []types.DeployedTrigger{
				{ID: "Ft104", Name: "Newer hook", Type: "webhook", DateCreated: 1700000400},
				{ID: "Ft103", Name: "Shortcut", Type: "shortcut", DateCreated: 1700000300},
				{ID: "Ft102", Name: "Schedule", Type: "scheduled", DateCreated: 1700000200},
				{ID: "Ft101", Name: "Event", Type: "event", DateCreated: 1700000100},
				{ID: "Ft100", Name: "Older hook", Type: "webhook", DateCreated: 1700000000},
			},
			setup: func(cm *shared.ClientsMock) {
				cm.API.On("ListCollaborators", mock.Anything, mock.Anything, mock.Anything).
					Return([]types.SlackUser{}, nil)
				cm.API.On("TriggerPermissionsList", mock.Anything, mock.Anything, mock.Anything).
					Return(types.PermissionAppCollaborators, []string{}, nil)
			},
			expectedOutputs: []string{
				"Event trigger:",
				"Event",
				"Scheduled trigger:",
				"Schedule",
				"Shortcut trigger:",
				"Shortcut",
				"Webhook triggers:",
				"Older hook",
				"Newer hook",
			},
		},
		"returns no text when there are no triggers": {
			triggers:        []types.DeployedTrigger{},
			setup:           func(cm *shared.ClientsMock) {},
			expectedOutputs: []string{},
		},
		"returns the error when an event trigger fails to print": {
			triggers: []types.DeployedTrigger{{ID: "Ft201", Type: "event"}},
			setup: func(cm *shared.ClientsMock) {
				cm.API.On("ListCollaborators", mock.Anything, mock.Anything, mock.Anything).
					Return([]types.SlackUser{}, errors.New("event_error"))
			},
			expectedErr: errors.New("event_error"),
		},
		"returns the error when a scheduled trigger fails to print": {
			triggers: []types.DeployedTrigger{{ID: "Ft202", Type: "scheduled"}},
			setup: func(cm *shared.ClientsMock) {
				cm.API.On("ListCollaborators", mock.Anything, mock.Anything, mock.Anything).
					Return([]types.SlackUser{}, errors.New("scheduled_error"))
			},
			expectedErr: errors.New("scheduled_error"),
		},
		"returns the error when a shortcut trigger fails to print": {
			triggers: []types.DeployedTrigger{{ID: "Ft203", Type: "shortcut"}},
			setup: func(cm *shared.ClientsMock) {
				cm.API.On("ListCollaborators", mock.Anything, mock.Anything, mock.Anything).
					Return([]types.SlackUser{}, errors.New("shortcut_error"))
			},
			expectedErr: errors.New("shortcut_error"),
		},
		"returns the error when a webhook trigger fails to print": {
			triggers: []types.DeployedTrigger{{ID: "Ft204", Type: "webhook"}},
			setup: func(cm *shared.ClientsMock) {
				cm.API.On("ListCollaborators", mock.Anything, mock.Anything, mock.Anything).
					Return([]types.SlackUser{}, errors.New("webhook_error"))
			},
			expectedErr: errors.New("webhook_error"),
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := slackcontext.MockContext(t.Context())
			clientsMock := shared.NewClientsMock()
			tc.setup(clientsMock)
			clientsMock.AddDefaultMocks()
			clients := shared.NewClientFactory(clientsMock.MockClientFactory())

			text, err := sprintTriggers(ctx, tc.triggers, clients, types.App{AppID: "A001"})
			if tc.expectedErr != nil {
				assert.Equal(t, tc.expectedErr, err)
				assert.Empty(t, text)
				return
			}
			assert.NoError(t, err)
			output := strings.Join(text, "\n")
			lastIndex := -1
			for _, expected := range tc.expectedOutputs {
				index := strings.Index(output[lastIndex+1:], expected)
				assert.GreaterOrEqual(t, index, 0, "expected %q in order", expected)
				lastIndex += index + 1
			}
			if len(tc.expectedOutputs) == 0 {
				assert.Empty(t, text)
			}
		})
	}
}
