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

package prompts

import (
	"testing"

	"github.com/slackapi/slack-cli/internal/iostreams"
	"github.com/slackapi/slack-cli/internal/shared"
	"github.com/slackapi/slack-cli/internal/shared/types"
	"github.com/slackapi/slack-cli/internal/slackcontext"
	"github.com/slackapi/slack-cli/internal/slackerror"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

func Test_AccessLabels(t *testing.T) {
	tests := map[string]struct {
		current         types.Permission
		expectedCurrent string
	}{
		"app_collaborators as current": {
			current:         types.PermissionAppCollaborators,
			expectedCurrent: "app collaborators only (current)",
		},
		"everyone as current": {
			current:         types.PermissionEveryone,
			expectedCurrent: "everyone (current)",
		},
		"named_entities as current": {
			current:         types.PermissionNamedEntities,
			expectedCurrent: "specific users (current)",
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			labels, distributions := AccessLabels(tc.current)
			assert.Len(t, labels, 3)
			assert.Len(t, distributions, 3)
			assert.Equal(t, tc.expectedCurrent, labels[0])
			assert.Equal(t, tc.current, distributions[0])
		})
	}
}

func Test_ChooseNamedEntityPrompt(t *testing.T) {
	tests := map[string]struct {
		grantFlag      bool
		revokeFlag     bool
		selectResponse iostreams.SelectPromptResponse
		selectErr      error
		inputResponse  string
		inputErr       error
		expectedAction string
		expectedUsers  string
		expectedInput  bool
		expectedErr    error
	}{
		"returns add with trimmed user IDs when granting access from the prompt": {
			selectResponse: iostreams.SelectPromptResponse{Prompt: true, Index: 0},
			inputResponse:  "U00001, U00002",
			expectedAction: "add",
			expectedUsers:  "U00001,U00002",
			expectedInput:  true,
		},
		"returns remove when revoking access from the prompt": {
			selectResponse: iostreams.SelectPromptResponse{Prompt: true, Index: 1},
			inputResponse:  "U00001",
			expectedAction: "remove",
			expectedUsers:  "U00001",
			expectedInput:  true,
		},
		"returns cancel without asking for user IDs": {
			selectResponse: iostreams.SelectPromptResponse{Prompt: true, Index: 2},
			expectedAction: "cancel",
		},
		"returns add when the grant flag is set": {
			grantFlag:      true,
			selectResponse: iostreams.SelectPromptResponse{Flag: true},
			inputResponse:  "U00003",
			expectedAction: "add",
			expectedUsers:  "U00003",
			expectedInput:  true,
		},
		"returns remove when the revoke flag is set": {
			revokeFlag:     true,
			selectResponse: iostreams.SelectPromptResponse{Flag: true},
			inputResponse:  "U00004",
			expectedAction: "remove",
			expectedUsers:  "U00004",
			expectedInput:  true,
		},
		"returns the error when the action prompt fails": {
			selectErr:   slackerror.New(slackerror.ErrProcessInterrupted),
			expectedErr: slackerror.New(slackerror.ErrProcessInterrupted),
		},
		"returns the error when the user IDs prompt fails": {
			selectResponse: iostreams.SelectPromptResponse{Prompt: true, Index: 0},
			inputErr:       slackerror.New(slackerror.ErrPrompt),
			expectedInput:  true,
			expectedErr:    slackerror.New(slackerror.ErrPrompt),
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := slackcontext.MockContext(t.Context())
			clientsMock := shared.NewClientsMock()
			var grant, revoke bool
			clientsMock.Config.Flags.BoolVar(&grant, "grant", false, "mock grant flag")
			clientsMock.Config.Flags.BoolVar(&revoke, "revoke", false, "mock revoke flag")
			if tc.grantFlag {
				_ = clientsMock.Config.Flags.Set("grant", "true")
			}
			if tc.revokeFlag {
				_ = clientsMock.Config.Flags.Set("revoke", "true")
			}
			clientsMock.IO.On(SelectPrompt, mock.Anything, "Choose an action", mock.Anything, mock.Anything).
				Return(tc.selectResponse, tc.selectErr)
			clientsMock.IO.On("InputPrompt", mock.Anything, mock.Anything, iostreams.InputPromptConfig{Required: true}).
				Return(tc.inputResponse, tc.inputErr)
			clientsMock.AddDefaultMocks()
			clients := shared.NewClientFactory(clientsMock.MockClientFactory())

			action, users, err := ChooseNamedEntityPrompt(ctx, clients)
			assert.Equal(t, tc.expectedErr, err)
			assert.Equal(t, tc.expectedAction, action)
			assert.Equal(t, tc.expectedUsers, users)
			if tc.expectedInput {
				clientsMock.IO.AssertCalled(t, "InputPrompt", mock.Anything, mock.Anything, mock.Anything)
			} else {
				clientsMock.IO.AssertNotCalled(t, "InputPrompt", mock.Anything, mock.Anything, mock.Anything)
			}
		})
	}
}

func Test_TriggerAccessLabels(t *testing.T) {
	tests := map[string]struct {
		current         types.Permission
		expectedCurrent string
	}{
		"app_collaborators as current": {
			current:         types.PermissionAppCollaborators,
			expectedCurrent: "app collaborators only (current)",
		},
		"everyone as current": {
			current:         types.PermissionEveryone,
			expectedCurrent: "everyone (current)",
		},
		"named_entities as current": {
			current:         types.PermissionNamedEntities,
			expectedCurrent: "specific entities (current)",
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			labels, distributions := TriggerAccessLabels(tc.current)
			assert.Len(t, labels, 3)
			assert.Len(t, distributions, 3)
			assert.Equal(t, tc.expectedCurrent, labels[0])
			assert.Equal(t, tc.current, distributions[0])
		})
	}
}

func Test_TriggerChooseNamedEntityActionPrompt(t *testing.T) {
	tests := map[string]struct {
		grantFlag      bool
		revokeFlag     bool
		selectResponse iostreams.SelectPromptResponse
		selectErr      error
		expectedAction string
		expectedErr    error
	}{
		"returns grant when granting access from the prompt": {
			selectResponse: iostreams.SelectPromptResponse{Prompt: true, Index: 0},
			expectedAction: "grant",
		},
		"returns revoke when revoking access from the prompt": {
			selectResponse: iostreams.SelectPromptResponse{Prompt: true, Index: 1},
			expectedAction: "revoke",
		},
		"returns cancel when cancelling from the prompt": {
			selectResponse: iostreams.SelectPromptResponse{Prompt: true, Index: 2},
			expectedAction: "cancel",
		},
		"returns grant when the grant flag is set": {
			grantFlag:      true,
			selectResponse: iostreams.SelectPromptResponse{Flag: true},
			expectedAction: "grant",
		},
		"returns revoke when the revoke flag is set": {
			revokeFlag:     true,
			selectResponse: iostreams.SelectPromptResponse{Flag: true},
			expectedAction: "revoke",
		},
		"returns the error when the action prompt fails": {
			selectErr:   slackerror.New(slackerror.ErrProcessInterrupted),
			expectedErr: slackerror.New(slackerror.ErrProcessInterrupted),
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := slackcontext.MockContext(t.Context())
			clientsMock := shared.NewClientsMock()
			var grant, revoke bool
			clientsMock.Config.Flags.BoolVar(&grant, "grant", false, "mock grant flag")
			clientsMock.Config.Flags.BoolVar(&revoke, "revoke", false, "mock revoke flag")
			if tc.grantFlag {
				_ = clientsMock.Config.Flags.Set("grant", "true")
			}
			if tc.revokeFlag {
				_ = clientsMock.Config.Flags.Set("revoke", "true")
			}
			clientsMock.IO.On(SelectPrompt, mock.Anything, "Choose an action", []string{"grant access", "revoke access", "cancel"}, mock.Anything).
				Return(tc.selectResponse, tc.selectErr)
			clientsMock.AddDefaultMocks()
			clients := shared.NewClientFactory(clientsMock.MockClientFactory())

			action, err := TriggerChooseNamedEntityActionPrompt(ctx, clients)
			assert.Equal(t, tc.expectedErr, err)
			assert.Equal(t, tc.expectedAction, action)
		})
	}
}

func Test_TriggerChooseNamedEntityPrompt(t *testing.T) {
	tests := map[string]struct {
		accessAction            string
		currentAccessType       types.Permission
		hasIncludeAppCollabFlag bool
		selectResponse          iostreams.SelectPromptResponse
		selectErr               error
		confirmResponse         bool
		inputPrompt             string
		inputResponse           string
		inputErr                error
		expectedAction          string
		expectedIDs             string
		expectedAddCollabs      bool
		expectedConfirm         bool
		expectedErr             error
	}{
		"returns cancel without asking for IDs": {
			accessAction:   "grant",
			selectResponse: iostreams.SelectPromptResponse{Prompt: true, Index: 4},
			expectedAction: "cancel",
		},
		"asks to include app collaborators when granting a user access": {
			accessAction:       "grant",
			currentAccessType:  types.PermissionAppCollaborators,
			selectResponse:     iostreams.SelectPromptResponse{Prompt: true, Index: 0},
			confirmResponse:    true,
			inputPrompt:        "Provide the ID(s) of one or more users in your workspace (e.g. 'U00001,U00002'):",
			inputResponse:      "u00001, u00002",
			expectedAction:     "add_user",
			expectedIDs:        "U00001,U00002",
			expectedAddCollabs: true,
			expectedConfirm:    true,
		},
		"skips the collaborators prompt when access is already named entities": {
			currentAccessType: types.PermissionNamedEntities,
			selectResponse:    iostreams.SelectPromptResponse{Prompt: true, Index: 4},
			inputPrompt:       "Provide the ID(s) of one or more workspaces (e.g. 'T00001,T00002'):",
			inputResponse:     "T00001",
			expectedAction:    "add_workspace",
			expectedIDs:       "T00001",
		},
		"skips the collaborators prompt when the include flag is set": {
			accessAction:            "grant",
			currentAccessType:       types.PermissionEveryone,
			hasIncludeAppCollabFlag: true,
			selectResponse:          iostreams.SelectPromptResponse{Prompt: true, Index: 3},
			inputPrompt:             "Provide the ID(s) of one or more organizations (e.g. 'E00001,E00002'):",
			inputResponse:           "E00001",
			expectedAction:          "add_organization",
			expectedIDs:             "E00001",
		},
		"asks for channel IDs when revoking a channel's access": {
			accessAction:   "revoke",
			selectResponse: iostreams.SelectPromptResponse{Prompt: true, Index: 1},
			inputPrompt:    "Provide the ID(s) of one or more channels in your workspace (e.g. 'C00001, C00002'):",
			inputResponse:  "C00001 ,C00002",
			expectedAction: "remove_channel",
			expectedIDs:    "C00001,C00002",
		},
		"returns the error when the action prompt fails": {
			selectErr:   slackerror.New(slackerror.ErrProcessInterrupted),
			expectedErr: slackerror.New(slackerror.ErrProcessInterrupted),
		},
		"returns the error when the IDs prompt fails": {
			accessAction:   "revoke",
			selectResponse: iostreams.SelectPromptResponse{Prompt: true, Index: 0},
			inputPrompt:    "Provide the ID(s) of one or more users in your workspace (e.g. 'U00001,U00002'):",
			inputErr:       slackerror.New(slackerror.ErrPrompt),
			expectedErr:    slackerror.New(slackerror.ErrPrompt),
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := slackcontext.MockContext(t.Context())
			clientsMock := shared.NewClientsMock()
			clientsMock.IO.On(SelectPrompt, mock.Anything, "Choose an action", mock.Anything, mock.Anything).
				Return(tc.selectResponse, tc.selectErr)
			clientsMock.IO.On("ConfirmPrompt", mock.Anything, "Include app collaborators?", mock.Anything).
				Return(tc.confirmResponse, nil)
			clientsMock.IO.On("InputPrompt", mock.Anything, tc.inputPrompt, iostreams.InputPromptConfig{Required: true}).
				Return(tc.inputResponse, tc.inputErr)
			clientsMock.AddDefaultMocks()
			clients := shared.NewClientFactory(clientsMock.MockClientFactory())

			action, ids, addCollabs, err := TriggerChooseNamedEntityPrompt(ctx, clients, tc.accessAction, tc.currentAccessType, tc.hasIncludeAppCollabFlag)
			assert.Equal(t, tc.expectedErr, err)
			assert.Equal(t, tc.expectedAction, action)
			assert.Equal(t, tc.expectedIDs, ids)
			assert.Equal(t, tc.expectedAddCollabs, addCollabs)
			if tc.expectedConfirm {
				clientsMock.IO.AssertCalled(t, "ConfirmPrompt", mock.Anything, mock.Anything, mock.Anything)
			} else {
				clientsMock.IO.AssertNotCalled(t, "ConfirmPrompt", mock.Anything, mock.Anything, mock.Anything)
			}
		})
	}
}

func Test_AddAppCollaboratorsToNamedEntitiesPrompt(t *testing.T) {
	tests := map[string]struct {
		confirmResponse bool
	}{
		"returns true when app collaborators are included": {
			confirmResponse: true,
		},
		"returns false when app collaborators are not included": {
			confirmResponse: false,
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := slackcontext.MockContext(t.Context())
			clientsMock := shared.NewClientsMock()
			var includeAppCollab bool
			clientsMock.Config.Flags.BoolVar(&includeAppCollab, "include-app-collaborators", false, "mock include app collaborators flag")
			expectedConfig := iostreams.ConfirmPromptConfig{
				Default: true,
				Flag:    clientsMock.Config.Flags.Lookup("include-app-collaborators"),
			}
			clientsMock.IO.On("ConfirmPrompt", mock.Anything, "Include app collaborators?", expectedConfig).
				Return(tc.confirmResponse, nil)
			clientsMock.AddDefaultMocks()
			clients := shared.NewClientFactory(clientsMock.MockClientFactory())

			included, err := AddAppCollaboratorsToNamedEntitiesPrompt(ctx, clients)
			assert.NoError(t, err)
			assert.Equal(t, tc.confirmResponse, included)
			clientsMock.IO.AssertCalled(t, "ConfirmPrompt", mock.Anything, "Include app collaborators?", expectedConfig)
		})
	}
}
