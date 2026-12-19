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

package function

import (
	"testing"

	"github.com/slackapi/slack-cli/internal/hooks"
	"github.com/slackapi/slack-cli/internal/iostreams"
	"github.com/slackapi/slack-cli/internal/shared"
	"github.com/slackapi/slack-cli/internal/shared/types"
	"github.com/slackapi/slack-cli/internal/slackcontext"
	"github.com/slackapi/slack-cli/internal/slackerror"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

func TestFunction_ChooseFunctionPrompt(t *testing.T) {
	tests := map[string]struct {
		withFlag      bool
		flag          string
		withPrompt    bool
		selectIndex   int
		withError     error
		expectedValue string
		expectedError error
	}{
		"errors without a flag and interactivity": {
			withFlag:      false,
			withError:     slackerror.New(slackerror.ErrPrompt),
			expectedError: slackerror.New(slackerror.ErrPrompt),
		},
		"returns the provided flag value": {
			withFlag:      true,
			flag:          "callback_name",
			expectedValue: "callback_name",
		},
		"selects the first ordered value": {
			withPrompt:    true,
			selectIndex:   0,
			expectedValue: "alphabet_function",
		},
		"selects the last ordered value": {
			withPrompt:    true,
			selectIndex:   3,
			expectedValue: "ordered_function",
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := slackcontext.MockContext(t.Context())
			clientsMock := shared.NewClientsMock()
			clientsMock.IO.On("SelectPrompt", mock.Anything, "Choose a function", mock.Anything, iostreams.MatchPromptConfig(iostreams.SelectPromptConfig{
				Flag: clientsMock.Config.Flags.Lookup("name"),
			})).Return(iostreams.SelectPromptResponse{
				Flag:   tc.withFlag,
				Prompt: tc.withPrompt,
				Option: tc.flag,
				Index:  tc.selectIndex,
			}, tc.withError)
			sdkConfigMock := hooks.NewSDKConfigMock()
			sdkConfigMock.Hooks.GetManifest.Command = "example"
			clientsMock.AddDefaultMocks()

			clients := shared.NewClientFactory(clientsMock.MockClientFactory(), func(clients *shared.ClientFactory) {
				clients.SDKConfig = sdkConfigMock
			})
			functions := []types.Function{
				{CallbackID: "alphabet_function"},
				{CallbackID: "hello_function"},
				{CallbackID: "ordered_function"},
				{CallbackID: "goodbye_function"},
			}
			value, err := chooseFunctionPrompt(ctx, clients, functions)
			if err != nil || tc.expectedError != nil {
				assert.Equal(t, tc.expectedError, err)
			} else {
				assert.Equal(t, tc.expectedValue, value)
			}
		})
	}

}

func Test_chooseDistributionPrompt(t *testing.T) {
	tests := map[string]struct {
		changedFlags         []string
		currentDistribution  types.Permission
		selection            iostreams.SelectPromptResponse
		selectErr            error
		confirmErr           error
		expectedDistribution types.Permission
		expectedErr          error
		expectedConfirm      bool
	}{
		"returns the current distribution when it is selected from the prompt": {
			currentDistribution:  types.PermissionEveryone,
			selection:            iostreams.SelectPromptResponse{Prompt: true, Index: 0},
			expectedDistribution: types.PermissionEveryone,
		},
		"returns app collaborators when the app collaborators flag is set": {
			changedFlags:         []string{"app-collaborators"},
			currentDistribution:  types.PermissionEveryone,
			selection:            iostreams.SelectPromptResponse{Flag: true},
			expectedDistribution: types.PermissionAppCollaborators,
		},
		"returns everyone when the everyone flag is set": {
			changedFlags:         []string{"everyone"},
			currentDistribution:  types.PermissionAppCollaborators,
			selection:            iostreams.SelectPromptResponse{Flag: true},
			expectedDistribution: types.PermissionEveryone,
		},
		"returns named entities when the users flag is set": {
			changedFlags:         []string{"users"},
			currentDistribution:  types.PermissionNamedEntities,
			selection:            iostreams.SelectPromptResponse{Flag: true},
			expectedDistribution: types.PermissionNamedEntities,
		},
		"returns named entities when the users flag is mixed with the app collaborators flag": {
			changedFlags:         []string{"app-collaborators", "users"},
			currentDistribution:  types.PermissionNamedEntities,
			selectErr:            slackerror.New(slackerror.ErrMismatchedFlags),
			expectedDistribution: types.PermissionNamedEntities,
		},
		"returns the error when the everyone flag is mixed with the users flag": {
			changedFlags:        []string{"everyone", "users"},
			currentDistribution: types.PermissionNamedEntities,
			selectErr:           slackerror.New(slackerror.ErrMismatchedFlags),
			expectedErr:         slackerror.New(slackerror.ErrMismatchedFlags),
		},
		"asks to keep collaborator access when moving from app collaborators to named entities": {
			changedFlags:         []string{"users"},
			currentDistribution:  types.PermissionAppCollaborators,
			selection:            iostreams.SelectPromptResponse{Flag: true},
			expectedDistribution: types.PermissionNamedEntities,
			expectedConfirm:      true,
		},
		"returns the error when the collaborator access prompt fails": {
			changedFlags:        []string{"users"},
			currentDistribution: types.PermissionEveryone,
			selection:           iostreams.SelectPromptResponse{Flag: true},
			confirmErr:          slackerror.New(slackerror.ErrPrompt),
			expectedErr:         slackerror.New(slackerror.ErrPrompt),
			expectedConfirm:     true,
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := slackcontext.MockContext(t.Context())
			clientsMock := shared.NewClientsMock()
			clientsMock.Config.Flags.String("users", "", "mock users flag")
			clientsMock.Config.Flags.Bool("app-collaborators", false, "mock app-collaborators flag")
			clientsMock.Config.Flags.Bool("everyone", false, "mock everyone flag")
			for _, flag := range tc.changedFlags {
				clientsMock.Config.Flags.Lookup(flag).Changed = true
			}
			clientsMock.API.On("FunctionDistributionList", mock.Anything, mock.Anything, "A123").
				Return(tc.currentDistribution, []types.FunctionDistributionUser{}, nil)
			clientsMock.IO.On("SelectPrompt", mock.Anything, "Who would you like to have access to your function?", mock.Anything, mock.Anything).
				Return(tc.selection, tc.selectErr)
			clientsMock.IO.On("ConfirmPrompt", mock.Anything, "Do you want your app collaborators to maintain their current access?", mock.Anything).
				Return(false, tc.confirmErr)
			clientsMock.AddDefaultMocks()
			clients := shared.NewClientFactory(clientsMock.MockClientFactory())

			distribution, err := chooseDistributionPrompt(ctx, clients, types.App{AppID: "A123"}, "xoxp-example")
			assert.Equal(t, tc.expectedErr, err)
			assert.Equal(t, tc.expectedDistribution, distribution)
			if tc.expectedConfirm {
				clientsMock.IO.AssertCalled(t, "ConfirmPrompt", mock.Anything, mock.Anything, mock.Anything)
			} else {
				clientsMock.IO.AssertNotCalled(t, "ConfirmPrompt", mock.Anything, mock.Anything, mock.Anything)
			}
		})
	}
}
