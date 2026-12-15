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
	"context"
	"strings"
	"testing"

	"github.com/slackapi/slack-cli/internal/iostreams"
	"github.com/slackapi/slack-cli/internal/shared"
	"github.com/slackapi/slack-cli/internal/shared/types"
	"github.com/slackapi/slack-cli/internal/slackcontext"
	"github.com/slackapi/slack-cli/internal/slackerror"
	"github.com/slackapi/slack-cli/test/testutil"
	"github.com/spf13/afero"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestFunctionDistributionCommand(t *testing.T) {
	var appSelectTeardown func()
	testutil.TableTestCommand(t, testutil.CommandTests{
		"pass flags to set distribution to app collaborators": {
			// TODO: passing --name flag so that we don't need to mock chooseFunctionPrompt, which needs a proper mock
			CmdArgs: []string{"--app-collaborators", "--name", "F1234"},
			ExpectedOutputs: []string{
				"Function 'F1234' can be added to workflows by app collaborators",
			},
			Setup: func(t *testing.T, ctx context.Context, clientsMock *shared.ClientsMock, clients *shared.ClientFactory) {
				// set distribution
				clientsMock.API.On("FunctionDistributionSet", mock.Anything, mock.Anything, mock.Anything, types.PermissionAppCollaborators, mock.Anything).
					Return([]types.FunctionDistributionUser{}, nil).Once()

				clientsMock.API.On("FunctionDistributionList", mock.Anything, mock.Anything, mock.Anything).
					Return(types.PermissionAppCollaborators, []types.FunctionDistributionUser{}, nil).Once()

				clientsMock.AddDefaultMocks()
				appSelectTeardown = setupMockAppSelection(installedProdApp)
				err := clients.AppClient().SaveDeployed(ctx, fakeApp)
				require.NoError(t, err, "Cant write apps.json")
			},
			Teardown: func() {
				appSelectTeardown()
			},
		},
		"pass flags to grant distribution to specific users": {
			// TODO: passing --name flag so that we don't need to mock chooseFunctionPrompt, which needs a proper mock
			CmdArgs: []string{"--users", "U00,U01", "--grant", "--name", "F1234"},
			ExpectedOutputs: []string{
				"Function access granted to the provided users",
				"Function 'F1234' can be added to workflows by the following users",
				"U00",
				"U01",
			},
			Setup: func(t *testing.T, ctx context.Context, clientsMock *shared.ClientsMock, clients *shared.ClientFactory) {
				// check if distribution type is named_entities
				clientsMock.API.On("FunctionDistributionList", mock.Anything, mock.Anything, mock.Anything).
					Return(types.PermissionAppCollaborators, []types.FunctionDistributionUser{}, nil).Once()
				// set distribution type to named_entities
				clientsMock.API.On("FunctionDistributionSet", mock.Anything, mock.Anything, mock.Anything, types.PermissionNamedEntities, mock.Anything).
					Return([]types.FunctionDistributionUser{}, nil).Once()
				// add users
				clientsMock.API.On("FunctionDistributionAddUsers", mock.Anything, mock.Anything, mock.Anything, "U00,U01").
					Return(nil).Once()
				// print access
				clientsMock.API.On("FunctionDistributionList", mock.Anything, mock.Anything, mock.Anything).
					Return(types.PermissionNamedEntities, []types.FunctionDistributionUser{{UserName: "user 0", ID: "U00"}, {UserName: "user 1", ID: "U01"}}, nil).Once()

				clientsMock.AddDefaultMocks()
				appSelectTeardown = setupMockAppSelection(installedProdApp)
				err := clients.AppClient().SaveDeployed(ctx, fakeApp)
				require.NoError(t, err, "Cant write apps.json")
			},
			Teardown: func() {
				appSelectTeardown()
			},
		},
		"pass flags to revoke distribution from specific users": {
			// TODO: passing --name flag so that we don't need to mock chooseFunctionPrompt, which needs a proper mock
			CmdArgs: []string{"--users", "U00", "--revoke", "--name", "F1234"},
			ExpectedOutputs: []string{
				"Function access revoked for the provided user",
				"Function 'F1234' can be added to workflows by the following users",
				"U01",
			},
			Setup: func(t *testing.T, ctx context.Context, clientsMock *shared.ClientsMock, clients *shared.ClientFactory) {
				// check if distribution type is named_entities
				clientsMock.API.On("FunctionDistributionList", mock.Anything, mock.Anything, mock.Anything).
					Return(types.PermissionNamedEntities, []types.FunctionDistributionUser{{UserName: "user 0", ID: "U00"}, {UserName: "user 1", ID: "U01"}}, nil).Once()
				// remove users
				clientsMock.API.On("FunctionDistributionRemoveUsers", mock.Anything, mock.Anything, mock.Anything, "U00").
					Return(nil).Once()
				// print access
				clientsMock.API.On("FunctionDistributionList", mock.Anything, mock.Anything, mock.Anything).
					Return(types.PermissionNamedEntities, []types.FunctionDistributionUser{{UserName: "user 1", ID: "U01"}}, nil).Once()

				clientsMock.AddDefaultMocks()
				appSelectTeardown = setupMockAppSelection(installedProdApp)
				err := clients.AppClient().SaveDeployed(ctx, fakeApp)
				require.NoError(t, err, "Cant write apps.json")
			},
			Teardown: func() {
				appSelectTeardown()
			},
		},
		"prompt to grant distribution to several users": {
			CmdArgs: []string{"--users", "", "--name", "F1234"},
			ExpectedOutputs: []string{
				"Function access granted to the provided users",
			},
			Setup: func(t *testing.T, ctx context.Context, clientsMock *shared.ClientsMock, clients *shared.ClientFactory) {
				clientsMock.API.On("FunctionDistributionList", mock.Anything, mock.Anything, mock.Anything).
					Return(types.PermissionNamedEntities, []types.FunctionDistributionUser{}, nil)
				clientsMock.IO.On("SelectPrompt", mock.Anything, "Who would you like to have access to your function?", mock.Anything, mock.Anything).
					Return(iostreams.SelectPromptResponse{Flag: true}, nil)
				clientsMock.IO.On("SelectPrompt", mock.Anything, "Choose an action", mock.Anything, mock.Anything).
					Return(iostreams.SelectPromptResponse{Prompt: true, Index: 0}, nil)
				clientsMock.IO.On("InputPrompt", mock.Anything, mock.Anything, mock.Anything).
					Return("U02,U03", nil)
				clientsMock.API.On("FunctionDistributionAddUsers", mock.Anything, mock.Anything, mock.Anything, "U02,U03").
					Return(nil).Once()

				clientsMock.AddDefaultMocks()
				appSelectTeardown = setupMockAppSelection(installedProdApp)
				err := clients.AppClient().SaveDeployed(ctx, fakeApp)
				require.NoError(t, err, "Cant write apps.json")
			},
			Teardown: func() {
				appSelectTeardown()
			},
		},
		"prompt to revoke distribution from one user": {
			CmdArgs: []string{"--users", "", "--name", "F1234"},
			ExpectedOutputs: []string{
				"Function access revoked for the provided user\n",
			},
			Setup: func(t *testing.T, ctx context.Context, clientsMock *shared.ClientsMock, clients *shared.ClientFactory) {
				clientsMock.API.On("FunctionDistributionList", mock.Anything, mock.Anything, mock.Anything).
					Return(types.PermissionNamedEntities, []types.FunctionDistributionUser{{UserName: "user 2", ID: "U02"}}, nil)
				clientsMock.IO.On("SelectPrompt", mock.Anything, "Who would you like to have access to your function?", mock.Anything, mock.Anything).
					Return(iostreams.SelectPromptResponse{Flag: true}, nil)
				clientsMock.IO.On("SelectPrompt", mock.Anything, "Choose an action", mock.Anything, mock.Anything).
					Return(iostreams.SelectPromptResponse{Prompt: true, Index: 1}, nil)
				clientsMock.IO.On("InputPrompt", mock.Anything, mock.Anything, mock.Anything).
					Return("U02", nil)
				clientsMock.API.On("FunctionDistributionRemoveUsers", mock.Anything, mock.Anything, mock.Anything, "U02").
					Return(nil).Once()

				clientsMock.AddDefaultMocks()
				appSelectTeardown = setupMockAppSelection(installedProdApp)
				err := clients.AppClient().SaveDeployed(ctx, fakeApp)
				require.NoError(t, err, "Cant write apps.json")
			},
			Teardown: func() {
				appSelectTeardown()
			},
		},
		"pass flags to retrieve only distribution information": {
			// TODO: passing --name flag so that we don't need to mock chooseFunctionPrompt, which needs a proper mock
			CmdArgs: []string{"--info", "--name", "F1234"},
			ExpectedOutputs: []string{
				"Function 'F1234' can be added to workflows by the following users",
				"everyone in the workspace",
			},
			Setup: func(t *testing.T, ctx context.Context, clientsMock *shared.ClientsMock, clients *shared.ClientFactory) {
				clientsMock.API.On("FunctionDistributionList", mock.Anything, "F1234", fakeApp.AppID).
					Return(types.PermissionEveryone, []types.FunctionDistributionUser{}, nil).Once()
				clientsMock.AddDefaultMocks()

				appSelectTeardown = setupMockAppSelection(installedProdApp)
				err := clients.AppClient().SaveDeployed(ctx, fakeApp)
				require.NoError(t, err, "Cant write apps.json")
			},
			ExpectedAsserts: func(t *testing.T, ctx context.Context, cm *shared.ClientsMock) {
				cm.API.AssertNotCalled(t, "FunctionDistributionAddUsers")
				cm.API.AssertNotCalled(t, "FunctionDistributionRemoveUsers")
				cm.API.AssertNotCalled(t, "FunctionDistributionSet")
			},
			Teardown: func() {
				appSelectTeardown()
			},
		},
		"attempt to read permissions with the file flag": {
			CmdArgs: []string{"--file", "permissions.json"},
			Setup: func(t *testing.T, ctx context.Context, clientsMock *shared.ClientsMock, clients *shared.ClientFactory) {
				clientsMock.AddDefaultMocks()
				appSelectTeardown = setupMockAppSelection(installedProdApp)
				err := clients.AppClient().SaveDeployed(ctx, fakeApp)
				require.NoError(t, err, "Cant write apps.json")
			},
			ExpectedErrorStrings: []string{"file does not exist"},
			Teardown: func() {
				appSelectTeardown()
			},
		},
	}, func(clients *shared.ClientFactory) *cobra.Command {
		cmd := NewDistributeCommand(clients)
		cmd.PreRunE = func(cmd *cobra.Command, args []string) error { return nil }
		return cmd
	})
}

func TestFunctionDistributionCommand_PermissionsFile(t *testing.T) {
	tests := map[string]struct {
		filename  string
		data      string
		functions map[string]struct {
			currentType      types.Permission
			currentEntities  []types.FunctionDistributionUser
			expectedType     types.Permission
			expectedEntities []types.FunctionDistributionUser
		}
		expectedError error
		expectedWarn  string
	}{
		"invalid file extension errors": {
			filename:      "permissions.jsn",
			data:          `{}`,
			expectedError: slackerror.New(slackerror.ErrUnknownFileType),
		},
		"invalid permission type errors": {
			filename: "permissions.json",
			data: `{
    "function_distribution": {
        "greeting_function": {
            "type": "every1"
        }
    }
}`,
			expectedError: slackerror.New(slackerror.ErrInvalidPermissionType),
		},
		"set permissions for multiple functions": {
			filename: "permissions.json",
			data: `{
    "function_distribution": {
        "greeting_function": {
            "type": "everyone"
        },
        "goodbye_function": {
            "type": "app_collaborators"
        },
        "momentary_function": {
            "type": "named_entities",
            "user_ids": ["USLACKBOT", "U123"]
        }
    }
}`,
			functions: map[string]struct {
				currentType      types.Permission
				currentEntities  []types.FunctionDistributionUser
				expectedType     types.Permission
				expectedEntities []types.FunctionDistributionUser
			}{
				"greeting_function": {
					currentType:      types.PermissionEveryone,
					currentEntities:  []types.FunctionDistributionUser{},
					expectedType:     types.PermissionEveryone,
					expectedEntities: []types.FunctionDistributionUser{},
				},
				"goodbye_function": {
					currentType:      types.PermissionEveryone,
					currentEntities:  []types.FunctionDistributionUser{},
					expectedType:     types.PermissionAppCollaborators,
					expectedEntities: []types.FunctionDistributionUser{},
				},
				"momentary_function": {
					currentType:     types.PermissionEveryone,
					currentEntities: []types.FunctionDistributionUser{},
					expectedType:    types.PermissionNamedEntities,
					expectedEntities: []types.FunctionDistributionUser{
						{ID: "USLACKBOT"},
						{ID: "U123"},
					},
				},
			},
			expectedError: nil,
			expectedWarn:  "",
		},
		"warn when removing permissions from all entities": {
			filename: "permissions.json",
			data: `{
    "function_distribution": {
        "greeting_function": {
            "type": "named_entities",
            "user_ids": []
        }
    }
}`,
			functions: map[string]struct {
				currentType      types.Permission
				currentEntities  []types.FunctionDistributionUser
				expectedType     types.Permission
				expectedEntities []types.FunctionDistributionUser
			}{
				"greeting_function": {
					currentType:      types.PermissionEveryone,
					currentEntities:  []types.FunctionDistributionUser{},
					expectedType:     types.PermissionNamedEntities,
					expectedEntities: []types.FunctionDistributionUser{},
				},
			},
			expectedError: nil,
			expectedWarn:  "No users will have access to 'greeting_function'",
		},
		"warn when named entities are ignored": {
			filename: "permissions.json",
			data: `{
    "function_distribution": {
        "goodbye_function": {
            "type": "app_collaborators",
            "user_ids": ["USLACKBOT"]
        }
    }
}`,
			functions: map[string]struct {
				currentType      types.Permission
				currentEntities  []types.FunctionDistributionUser
				expectedType     types.Permission
				expectedEntities []types.FunctionDistributionUser
			}{
				"goodbye_function": {
					currentType: types.PermissionNamedEntities,
					currentEntities: []types.FunctionDistributionUser{
						{ID: "USLACKBOT"},
					},
					expectedType:     types.PermissionAppCollaborators,
					expectedEntities: []types.FunctionDistributionUser{},
				},
			},
			expectedError: nil,
			expectedWarn:  "The supplied user IDs to 'goodbye_function' are overridden by the 'app_collaborators' permission",
		},
		"correctly unmarshal yaml permissions": {
			filename: "function-perms.yaml",
			data: `function_distribution:
  greeting_function:
    type: everyone
  goodbye_function:
    type: app_collaborators`,
			functions: map[string]struct {
				currentType      types.Permission
				currentEntities  []types.FunctionDistributionUser
				expectedType     types.Permission
				expectedEntities []types.FunctionDistributionUser
			}{
				"greeting_function": {
					currentType:      types.PermissionAppCollaborators,
					currentEntities:  []types.FunctionDistributionUser{},
					expectedType:     types.PermissionEveryone,
					expectedEntities: []types.FunctionDistributionUser{},
				},
				"goodbye_function": {
					currentType: types.PermissionNamedEntities,
					currentEntities: []types.FunctionDistributionUser{
						{ID: "USLACKBOT"},
					},
					expectedType:     types.PermissionAppCollaborators,
					expectedEntities: []types.FunctionDistributionUser{},
				},
			},
			expectedError: nil,
			expectedWarn:  "",
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := slackcontext.MockContext(t.Context())
			clientsMock := shared.NewClientsMock()
			clientsMock.IO.AddDefaultMocks()
			err := afero.WriteFile(clientsMock.Fs, tc.filename, []byte(tc.data), 0644)
			require.NoError(t, err)
			for function, permissions := range tc.functions {
				clientsMock.API.On("FunctionDistributionList", mock.Anything, function, mock.Anything).
					Return(permissions.currentType, permissions.currentEntities, nil)
			}
			clientsMock.API.On("FunctionDistributionRemoveUsers", mock.Anything, mock.Anything, mock.Anything, mock.Anything).
				Return(nil)
			clientsMock.API.On("FunctionDistributionSet", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything).
				Return([]types.FunctionDistributionUser{}, nil)

			clients := shared.NewClientFactory(clientsMock.MockClientFactory())
			app := types.App{AppID: "A123"}

			err = distributePermissionFile(ctx, clients, app, tc.filename)
			if err != nil || tc.expectedError != nil {
				assert.Equal(t,
					slackerror.ToSlackError(tc.expectedError).Code,
					slackerror.ToSlackError(err).Code)
			}
			if clientsMock.GetCombinedOutput() != "" || tc.expectedWarn != "" {
				assert.Contains(t, clientsMock.GetCombinedOutput(), tc.expectedWarn)
			}
			for function, permissions := range tc.functions {
				entityIDs := []string{}
				for _, entity := range permissions.expectedEntities {
					entityIDs = append(entityIDs, entity.ID)
				}
				entities := strings.Join(entityIDs, ",")
				clientsMock.API.AssertCalled(t, "FunctionDistributionSet", mock.Anything, function, app.AppID, permissions.expectedType, entities)
			}
		})
	}
}

func TestFunctionDistributeCommand_UpdateNamedEntitiesDistribution(t *testing.T) {
	tests := map[string]struct {
		currentEntities []types.FunctionDistributionUser
		updatedEntities []string
		removedEntities string
	}{
		"no change to an empty distribution": {
			[]types.FunctionDistributionUser{},
			[]string{},
			"",
		},
		"entities are added to distribution": {
			[]types.FunctionDistributionUser{},
			[]string{"USLACKBOT", "U123"},
			"",
		},
		"entities are removed from a distribution": {
			[]types.FunctionDistributionUser{
				{ID: "USLACKBOT"},
				{ID: "U123"},
			},
			[]string{},
			"USLACKBOT,U123",
		},
		"only included entities are distributed": {
			[]types.FunctionDistributionUser{
				{ID: "USLACKBOT"},
				{ID: "U123"},
			},
			[]string{"U123", "U456"},
			"USLACKBOT",
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := slackcontext.MockContext(t.Context())
			clientsMock := shared.NewClientsMock()
			clientsMock.API.On("FunctionDistributionSet", mock.Anything, mock.Anything, mock.Anything, types.PermissionNamedEntities, mock.Anything).
				Return([]types.FunctionDistributionUser{}, nil).
				Run(func(args mock.Arguments) {
					clientsMock.API.On("FunctionDistributionList", mock.Anything, mock.Anything, mock.Anything).
						Return(types.PermissionNamedEntities, tc.currentEntities, nil).
						Run(func(args mock.Arguments) {
							clientsMock.API.On("FunctionDistributionRemoveUsers", mock.Anything, mock.Anything, mock.Anything, mock.Anything).
								Return(nil)
						})
				})

			app := types.App{AppID: "A123"}
			function := "Ft123"
			clients := shared.NewClientFactory(clientsMock.MockClientFactory())

			err := updateNamedEntitiesDistribution(ctx, clients, app, function, tc.updatedEntities)
			assert.NoError(t, err)
			clientsMock.API.AssertCalled(t, "FunctionDistributionList", mock.Anything, function, app.AppID)
			entities := strings.Join(tc.updatedEntities, ",")
			clientsMock.API.AssertCalled(t, "FunctionDistributionSet", mock.Anything, function, app.AppID, types.PermissionNamedEntities, entities)
			clientsMock.API.AssertCalled(t, "FunctionDistributionRemoveUsers", mock.Anything, function, app.AppID, tc.removedEntities)
		})
	}
}

func Test_AddCollaboratorsToNamedEntities(t *testing.T) {
	tests := map[string]struct {
		collaborators []types.SlackUser
		listErr       error
		distListErr   error
		distSetErr    error
		addUsersErr   error
		distType      types.Permission
		expectedUsers string
		expectedErr   error
	}{
		"sets named entities distribution and adds every collaborator": {
			collaborators: []types.SlackUser{{ID: "U123"}, {ID: "U456"}},
			distType:      types.PermissionAppCollaborators,
			expectedUsers: "U123,U456",
		},
		"adds collaborators without resetting a named entities distribution": {
			collaborators: []types.SlackUser{{ID: "U123"}},
			distType:      types.PermissionNamedEntities,
			expectedUsers: "U123",
		},
		"does nothing when the app has no collaborators": {
			collaborators: []types.SlackUser{},
		},
		"returns the error when listing collaborators fails": {
			listErr:     slackerror.New(slackerror.ErrHTTPRequestFailed),
			expectedErr: slackerror.New(slackerror.ErrHTTPRequestFailed),
		},
		"returns the error when listing the distribution fails": {
			collaborators: []types.SlackUser{{ID: "U123"}},
			distListErr:   slackerror.New(slackerror.ErrHTTPRequestFailed),
			expectedErr:   slackerror.New(slackerror.ErrHTTPRequestFailed),
		},
		"returns the error when setting the distribution fails": {
			collaborators: []types.SlackUser{{ID: "U123"}},
			distType:      types.PermissionAppCollaborators,
			distSetErr:    slackerror.New(slackerror.ErrHTTPRequestFailed),
			expectedErr:   slackerror.New(slackerror.ErrHTTPRequestFailed),
		},
		"returns the error when adding users fails": {
			collaborators: []types.SlackUser{{ID: "U123"}},
			distType:      types.PermissionNamedEntities,
			addUsersErr:   slackerror.New(slackerror.ErrHTTPRequestFailed),
			expectedErr:   slackerror.New(slackerror.ErrHTTPRequestFailed),
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := slackcontext.MockContext(t.Context())
			clientsMock := shared.NewClientsMock()
			clientsMock.API.On("ListCollaborators", mock.Anything, "xoxp-example", "A123").
				Return(tc.collaborators, tc.listErr)
			clientsMock.API.On("FunctionDistributionList", mock.Anything, mock.Anything, "A123").
				Return(tc.distType, []types.FunctionDistributionUser{}, tc.distListErr)
			clientsMock.API.On("FunctionDistributionSet", mock.Anything, mock.Anything, "A123", types.PermissionNamedEntities, "").
				Return([]types.FunctionDistributionUser{}, tc.distSetErr)
			clientsMock.API.On("FunctionDistributionAddUsers", mock.Anything, mock.Anything, "A123", mock.Anything).
				Return(tc.addUsersErr)
			clients := shared.NewClientFactory(clientsMock.MockClientFactory())

			err := AddCollaboratorsToNamedEntities(ctx, clients, types.App{AppID: "A123"}, "xoxp-example")
			assert.Equal(t, tc.expectedErr, err)
			if tc.expectedErr != nil {
				if tc.addUsersErr == nil {
					clientsMock.API.AssertNotCalled(t, "FunctionDistributionAddUsers", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
				}
				return
			}
			if tc.expectedUsers == "" {
				clientsMock.API.AssertNotCalled(t, "FunctionDistributionAddUsers", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
				clientsMock.API.AssertNotCalled(t, "FunctionDistributionSet", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything)
				return
			}
			clientsMock.API.AssertCalled(t, "FunctionDistributionAddUsers", mock.Anything, mock.Anything, "A123", tc.expectedUsers)
			if tc.distType == types.PermissionNamedEntities {
				clientsMock.API.AssertNotCalled(t, "FunctionDistributionSet", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything)
			} else {
				clientsMock.API.AssertCalled(t, "FunctionDistributionSet", mock.Anything, mock.Anything, "A123", types.PermissionNamedEntities, "")
			}
		})
	}
}

func Test_handleUpdate(t *testing.T) {
	var appSelectTeardown func()
	setupApp := func(t *testing.T, ctx context.Context, clientsMock *shared.ClientsMock, clients *shared.ClientFactory) {
		clientsMock.AddDefaultMocks()
		appSelectTeardown = setupMockAppSelection(installedProdApp)
		err := clients.AppClient().SaveDeployed(ctx, fakeApp)
		require.NoError(t, err, "Cant write apps.json")
	}
	testutil.TableTestCommand(t, testutil.CommandTests{
		"errors when setting the distribution to app collaborators fails": {
			CmdArgs: []string{"--app-collaborators", "--name", "F1234"},
			Setup: func(t *testing.T, ctx context.Context, clientsMock *shared.ClientsMock, clients *shared.ClientFactory) {
				clientsMock.API.On("FunctionDistributionSet", mock.Anything, mock.Anything, mock.Anything, types.PermissionAppCollaborators, mock.Anything).
					Return([]types.FunctionDistributionUser{}, slackerror.New(slackerror.ErrHTTPRequestFailed))
				setupApp(t, ctx, clientsMock, clients)
			},
			ExpectedError: slackerror.New(slackerror.ErrHTTPRequestFailed),
			Teardown:      func() { appSelectTeardown() },
		},
		"errors when granting access without the users flag": {
			CmdArgs:       []string{"--grant", "--name", "F1234"},
			Setup:         setupApp,
			ExpectedError: slackerror.New(slackerror.ErrMissingFlag),
			Teardown:      func() { appSelectTeardown() },
		},
		"errors when granting access cannot read the current distribution": {
			CmdArgs: []string{"--users", "U00", "--grant", "--name", "F1234"},
			Setup: func(t *testing.T, ctx context.Context, clientsMock *shared.ClientsMock, clients *shared.ClientFactory) {
				clientsMock.API.On("FunctionDistributionList", mock.Anything, mock.Anything, mock.Anything).
					Return(types.Permission(""), []types.FunctionDistributionUser{}, slackerror.New(slackerror.ErrHTTPRequestFailed))
				setupApp(t, ctx, clientsMock, clients)
			},
			ExpectedError: slackerror.New(slackerror.ErrHTTPRequestFailed),
			Teardown:      func() { appSelectTeardown() },
		},
		"errors when granting access to the users fails": {
			CmdArgs: []string{"--users", "U00", "--grant", "--name", "F1234"},
			Setup: func(t *testing.T, ctx context.Context, clientsMock *shared.ClientsMock, clients *shared.ClientFactory) {
				clientsMock.API.On("FunctionDistributionList", mock.Anything, mock.Anything, mock.Anything).
					Return(types.PermissionNamedEntities, []types.FunctionDistributionUser{}, nil)
				clientsMock.API.On("FunctionDistributionAddUsers", mock.Anything, mock.Anything, mock.Anything, "U00").
					Return(slackerror.New(slackerror.ErrHTTPRequestFailed))
				setupApp(t, ctx, clientsMock, clients)
			},
			ExpectedError: slackerror.New(slackerror.ErrHTTPRequestFailed),
			Teardown:      func() { appSelectTeardown() },
		},
		"errors when revoking access without the users flag": {
			CmdArgs:       []string{"--revoke", "--name", "F1234"},
			Setup:         setupApp,
			ExpectedError: slackerror.New(slackerror.ErrMissingFlag),
			Teardown:      func() { appSelectTeardown() },
		},
		"errors when revoking access from the users fails": {
			CmdArgs: []string{"--users", "U00", "--revoke", "--name", "F1234"},
			Setup: func(t *testing.T, ctx context.Context, clientsMock *shared.ClientsMock, clients *shared.ClientFactory) {
				clientsMock.API.On("FunctionDistributionRemoveUsers", mock.Anything, mock.Anything, mock.Anything, "U00").
					Return(slackerror.New(slackerror.ErrHTTPRequestFailed))
				setupApp(t, ctx, clientsMock, clients)
			},
			ExpectedError: slackerror.New(slackerror.ErrHTTPRequestFailed),
			Teardown:      func() { appSelectTeardown() },
		},
		"errors when the distribution prompt cannot read the current distribution": {
			CmdArgs: []string{"--name", "F1234"},
			Setup: func(t *testing.T, ctx context.Context, clientsMock *shared.ClientsMock, clients *shared.ClientFactory) {
				clientsMock.API.On("FunctionDistributionList", mock.Anything, mock.Anything, mock.Anything).
					Return(types.Permission(""), []types.FunctionDistributionUser{}, slackerror.New(slackerror.ErrHTTPRequestFailed))
				setupApp(t, ctx, clientsMock, clients)
			},
			ExpectedError: slackerror.New(slackerror.ErrHTTPRequestFailed),
			Teardown:      func() { appSelectTeardown() },
		},
		"errors when adding prompted users fails": {
			CmdArgs: []string{"--users", "", "--name", "F1234"},
			Setup: func(t *testing.T, ctx context.Context, clientsMock *shared.ClientsMock, clients *shared.ClientFactory) {
				clientsMock.API.On("FunctionDistributionList", mock.Anything, mock.Anything, mock.Anything).
					Return(types.PermissionNamedEntities, []types.FunctionDistributionUser{}, nil)
				clientsMock.IO.On("SelectPrompt", mock.Anything, "Who would you like to have access to your function?", mock.Anything, mock.Anything).
					Return(iostreams.SelectPromptResponse{Flag: true}, nil)
				clientsMock.IO.On("SelectPrompt", mock.Anything, "Choose an action", mock.Anything, mock.Anything).
					Return(iostreams.SelectPromptResponse{Prompt: true, Index: 0}, nil)
				clientsMock.IO.On("InputPrompt", mock.Anything, mock.Anything, mock.Anything).
					Return("U02", nil)
				clientsMock.API.On("FunctionDistributionAddUsers", mock.Anything, mock.Anything, mock.Anything, "U02").
					Return(slackerror.New(slackerror.ErrHTTPRequestFailed))
				setupApp(t, ctx, clientsMock, clients)
			},
			ExpectedError: slackerror.New(slackerror.ErrHTTPRequestFailed),
			Teardown:      func() { appSelectTeardown() },
		},
		"errors when removing prompted users fails": {
			CmdArgs: []string{"--users", "", "--name", "F1234"},
			Setup: func(t *testing.T, ctx context.Context, clientsMock *shared.ClientsMock, clients *shared.ClientFactory) {
				clientsMock.API.On("FunctionDistributionList", mock.Anything, mock.Anything, mock.Anything).
					Return(types.PermissionNamedEntities, []types.FunctionDistributionUser{{UserName: "user 2", ID: "U02"}}, nil)
				clientsMock.IO.On("SelectPrompt", mock.Anything, "Who would you like to have access to your function?", mock.Anything, mock.Anything).
					Return(iostreams.SelectPromptResponse{Flag: true}, nil)
				clientsMock.IO.On("SelectPrompt", mock.Anything, "Choose an action", mock.Anything, mock.Anything).
					Return(iostreams.SelectPromptResponse{Prompt: true, Index: 1}, nil)
				clientsMock.IO.On("InputPrompt", mock.Anything, mock.Anything, mock.Anything).
					Return("U02", nil)
				clientsMock.API.On("FunctionDistributionRemoveUsers", mock.Anything, mock.Anything, mock.Anything, "U02").
					Return(slackerror.New(slackerror.ErrHTTPRequestFailed))
				setupApp(t, ctx, clientsMock, clients)
			},
			ExpectedError: slackerror.New(slackerror.ErrHTTPRequestFailed),
			Teardown:      func() { appSelectTeardown() },
		},
	}, func(clients *shared.ClientFactory) *cobra.Command {
		cmd := NewDistributeCommand(clients)
		cmd.PreRunE = func(cmd *cobra.Command, args []string) error { return nil }
		return cmd
	})
}

func Test_printEntityAccess(t *testing.T) {
	tests := map[string]struct {
		distType        types.Permission
		users           []types.FunctionDistributionUser
		listErr         error
		expectedOutputs []string
		expectedErr     error
	}{
		"prints each user with access, with an email when it is known": {
			distType: types.PermissionNamedEntities,
			users: []types.FunctionDistributionUser{
				{ID: "U123", UserName: "alice", Email: "alice@example.com"},
				{ID: "U456", UserName: "bob"},
			},
			expectedOutputs: []string{
				"The following users currently have access",
				"alice (U123, alice@example.com)",
				"bob (U456)",
			},
		},
		"prints that no one has access when the named entities list is empty": {
			distType:        types.PermissionNamedEntities,
			expectedOutputs: []string{"No one has access yet"},
		},
		"prints nothing when the distribution is not named entities": {
			distType: types.PermissionEveryone,
		},
		"returns the error when listing the distribution fails": {
			listErr:     slackerror.New(slackerror.ErrHTTPRequestFailed),
			expectedErr: slackerror.New(slackerror.ErrHTTPRequestFailed),
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := slackcontext.MockContext(t.Context())
			clientsMock := shared.NewClientsMock()
			clientsMock.API.On("FunctionDistributionList", mock.Anything, mock.Anything, "A123").
				Return(tc.distType, tc.users, tc.listErr)
			clients := shared.NewClientFactory(clientsMock.MockClientFactory())

			err := printEntityAccess(ctx, &cobra.Command{}, clients, types.App{AppID: "A123"})
			assert.Equal(t, tc.expectedErr, err)
			output := clientsMock.GetStdoutOutput()
			if len(tc.expectedOutputs) == 0 {
				assert.Empty(t, output)
			}
			for _, expected := range tc.expectedOutputs {
				assert.Contains(t, output, expected)
			}
		})
	}
}
