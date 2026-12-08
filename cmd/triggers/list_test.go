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
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/slackapi/slack-cli/internal/api"
	"github.com/slackapi/slack-cli/internal/prompts"
	"github.com/slackapi/slack-cli/internal/shared"
	"github.com/slackapi/slack-cli/internal/shared/types"
	"github.com/slackapi/slack-cli/internal/slackcontext"
	"github.com/slackapi/slack-cli/test/testutil"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

func TestTriggersListCommand(t *testing.T) {
	var appSelectTeardown func()

	var triggerListRequestArgs api.TriggerListRequest
	testutil.TableTestCommand(t, testutil.CommandTests{
		"list no triggers": {
			CmdArgs: []string{},
			Setup: func(t *testing.T, ctx context.Context, clientsMock *shared.ClientsMock, clients *shared.ClientFactory) {
				appSelectTeardown = setupMockListAppSelection(installedProdApp)

				// Mock API responses
				triggerListRequestArgs = api.TriggerListRequest{
					AppID:  fakeAppID,
					Limit:  listFlags.triggerLimit,
					Cursor: "",
					Type:   listFlags.triggerType,
				}
				clientsMock.API.On("WorkflowsTriggersList", mock.Anything, mock.Anything, triggerListRequestArgs).Return([]types.DeployedTrigger{}, "", nil)

				clientsMock.AddDefaultMocks()
			},
			Teardown: func() {
				appSelectTeardown()
			},
			ExpectedOutputs: []string{
				"Listing triggers installed to the app...",
				"There are no triggers installed for the app",
			},
			ExpectedAsserts: func(t *testing.T, ctx context.Context, clientsMock *shared.ClientsMock) {
				clientsMock.API.AssertCalled(t, "WorkflowsTriggersList", mock.Anything, mock.Anything, triggerListRequestArgs)
			},
		},

		"list one trigger for a workspace app": {
			CmdArgs: []string{},
			Setup: func(t *testing.T, ctx context.Context, clientsMock *shared.ClientsMock, clients *shared.ClientFactory) {
				appSelectTeardown = setupMockListAppSelection(installedProdApp)

				// Mock API responses
				triggerListRequestArgs = api.TriggerListRequest{
					AppID:  fakeAppID,
					Limit:  listFlags.triggerLimit,
					Cursor: "",
					Type:   listFlags.triggerType,
				}
				clientsMock.API.On("WorkflowsTriggersList", mock.Anything, mock.Anything, triggerListRequestArgs).Return(
					[]types.DeployedTrigger{
						createFakeTrigger(fakeTriggerID, fakeTriggerName, fakeAppID, "shortcut"),
					},
					"",
					nil,
				)
				clientsMock.API.On("ListCollaborators", mock.Anything, mock.Anything, mock.Anything).Return([]types.SlackUser{}, nil)
				clientsMock.API.On("TriggerPermissionsList", mock.Anything, mock.Anything, mock.Anything).Return(types.PermissionEveryone, []string{}, nil)

				clientsMock.AddDefaultMocks()
			},
			Teardown: func() {
				appSelectTeardown()
			},
			ExpectedOutputs: []string{
				"Listing triggers installed to the app...",
				fmt.Sprintf("%s %s (%s)", fakeTriggerName, fakeTriggerID, "shortcut"),
				"everyone in the workspace",
			},
			ExpectedAsserts: func(t *testing.T, ctx context.Context, clientsMock *shared.ClientsMock) {
				clientsMock.API.AssertCalled(t, "WorkflowsTriggersList", mock.Anything, mock.Anything, triggerListRequestArgs)
			},
		},

		"list one trigger for an org app": {
			CmdArgs: []string{},
			Setup: func(t *testing.T, ctx context.Context, clientsMock *shared.ClientsMock, clients *shared.ClientFactory) {
				appSelectTeardown = setupMockListAppSelection(installedProdOrgApp)

				// Mock API responses
				triggerListRequestArgs = api.TriggerListRequest{
					AppID:  fakeAppID,
					Limit:  listFlags.triggerLimit,
					Cursor: "",
					Type:   listFlags.triggerType,
				}
				clientsMock.API.On("WorkflowsTriggersList", mock.Anything, mock.Anything, triggerListRequestArgs).Return(
					[]types.DeployedTrigger{
						createFakeTrigger(fakeTriggerID, fakeTriggerName, fakeAppID, "shortcut"),
					},
					"",
					nil,
				)
				clientsMock.API.On("ListCollaborators", mock.Anything, mock.Anything, mock.Anything).Return([]types.SlackUser{}, nil)
				clientsMock.API.On("TriggerPermissionsList", mock.Anything, mock.Anything, mock.Anything).Return(types.PermissionEveryone, []string{}, nil)

				clientsMock.AddDefaultMocks()
			},
			Teardown: func() {
				appSelectTeardown()
			},
			ExpectedOutputs: []string{
				"Listing triggers installed to the app...",
				fmt.Sprintf("%s %s (%s)", fakeTriggerName, fakeTriggerID, "shortcut"),
				"everyone in all workspaces in this org granted to this app",
			},
			ExpectedAsserts: func(t *testing.T, ctx context.Context, clientsMock *shared.ClientsMock) {
				clientsMock.API.AssertCalled(t, "WorkflowsTriggersList", mock.Anything, mock.Anything, triggerListRequestArgs)
			},
		},

		"list multiple triggers": {
			CmdArgs: []string{},
			Setup: func(t *testing.T, ctx context.Context, clientsMock *shared.ClientsMock, clients *shared.ClientFactory) {
				appSelectTeardown = setupMockListAppSelection(installedProdApp)

				// Mock API responses
				triggerListRequestArgs = api.TriggerListRequest{
					AppID:  fakeAppID,
					Limit:  listFlags.triggerLimit,
					Cursor: "",
					Type:   listFlags.triggerType,
				}
				clientsMock.API.On("WorkflowsTriggersList", mock.Anything, mock.Anything, triggerListRequestArgs).Return(
					[]types.DeployedTrigger{
						createFakeTrigger(fakeTriggerID, fakeTriggerName, fakeAppID, "shortcut"),
						createFakeTrigger(fakeTriggerID, fakeTriggerName, fakeAppID, "scheduled"),
					},
					"",
					nil,
				)
				clientsMock.API.On("ListCollaborators", mock.Anything, mock.Anything, mock.Anything).Return([]types.SlackUser{}, nil)
				clientsMock.API.On("TriggerPermissionsList", mock.Anything, mock.Anything, mock.Anything).Return(types.PermissionEveryone, []string{}, nil)

				clientsMock.AddDefaultMocks()
			},
			Teardown: func() {
				appSelectTeardown()
			},
			ExpectedOutputs: []string{
				"Listing triggers installed to the app...",
				fmt.Sprintf("%s %s (%s)", fakeTriggerName, fakeTriggerID, "shortcut"),
				fmt.Sprintf("Trigger ID: %s (%s)", fakeTriggerID, "scheduled"),
			},
			ExpectedAsserts: func(t *testing.T, ctx context.Context, clientsMock *shared.ClientsMock) {
				clientsMock.API.AssertCalled(t, "WorkflowsTriggersList", mock.Anything, mock.Anything, triggerListRequestArgs)
			},
		},

		"list more triggers when confirmed": {
			CmdArgs: []string{},
			Setup: func(t *testing.T, ctx context.Context, clientsMock *shared.ClientsMock, clients *shared.ClientFactory) {
				appSelectTeardown = setupMockListAppSelection(installedProdApp)

				// Mock API responses
				triggerListRequestArgs = api.TriggerListRequest{
					AppID:  fakeAppID,
					Limit:  listFlags.triggerLimit,
					Cursor: "",
					Type:   listFlags.triggerType,
				}
				clientsMock.API.On("WorkflowsTriggersList", mock.Anything, mock.Anything, triggerListRequestArgs).Return(
					[]types.DeployedTrigger{
						createFakeTrigger(fakeTriggerID, fakeTriggerName, fakeAppID, "shortcut"),
					},
					"next-page",
					nil,
				)
				clientsMock.IO.On("ConfirmPrompt", mock.Anything, "Show more triggers?", mock.Anything).Return(true, nil)
				nextPageRequestArgs := triggerListRequestArgs
				nextPageRequestArgs.Cursor = "next-page"
				clientsMock.API.On("WorkflowsTriggersList", mock.Anything, mock.Anything, nextPageRequestArgs).Return(
					[]types.DeployedTrigger{
						createFakeTrigger("Ft0002", "Next Page Trigger", fakeAppID, "shortcut"),
					},
					"",
					nil,
				)
				clientsMock.API.On("ListCollaborators", mock.Anything, mock.Anything, mock.Anything).Return([]types.SlackUser{}, nil)
				clientsMock.API.On("TriggerPermissionsList", mock.Anything, mock.Anything, mock.Anything).Return(types.PermissionEveryone, []string{}, nil)

				clientsMock.AddDefaultMocks()
			},
			Teardown: func() {
				appSelectTeardown()
			},
			ExpectedOutputs: []string{
				fmt.Sprintf("%s %s (%s)", fakeTriggerName, fakeTriggerID, "shortcut"),
				fmt.Sprintf("%s %s (%s)", "Next Page Trigger", "Ft0002", "shortcut"),
			},
			ExpectedAsserts: func(t *testing.T, ctx context.Context, clientsMock *shared.ClientsMock) {
				clientsMock.IO.AssertNumberOfCalls(t, "ConfirmPrompt", 1)
				clientsMock.API.AssertNumberOfCalls(t, "WorkflowsTriggersList", 2)
			},
		},

		"list no more triggers when declined": {
			CmdArgs: []string{},
			Setup: func(t *testing.T, ctx context.Context, clientsMock *shared.ClientsMock, clients *shared.ClientFactory) {
				appSelectTeardown = setupMockListAppSelection(installedProdApp)

				// Mock API responses
				triggerListRequestArgs = api.TriggerListRequest{
					AppID:  fakeAppID,
					Limit:  listFlags.triggerLimit,
					Cursor: "",
					Type:   listFlags.triggerType,
				}
				clientsMock.API.On("WorkflowsTriggersList", mock.Anything, mock.Anything, triggerListRequestArgs).Return(
					[]types.DeployedTrigger{
						createFakeTrigger(fakeTriggerID, fakeTriggerName, fakeAppID, "shortcut"),
					},
					"next-page",
					nil,
				)
				clientsMock.IO.On("ConfirmPrompt", mock.Anything, "Show more triggers?", mock.Anything).Return(false, nil)
				clientsMock.API.On("ListCollaborators", mock.Anything, mock.Anything, mock.Anything).Return([]types.SlackUser{}, nil)
				clientsMock.API.On("TriggerPermissionsList", mock.Anything, mock.Anything, mock.Anything).Return(types.PermissionEveryone, []string{}, nil)

				clientsMock.AddDefaultMocks()
			},
			Teardown: func() {
				appSelectTeardown()
			},
			ExpectedOutputs: []string{
				fmt.Sprintf("%s %s (%s)", fakeTriggerName, fakeTriggerID, "shortcut"),
			},
			ExpectedAsserts: func(t *testing.T, ctx context.Context, clientsMock *shared.ClientsMock) {
				clientsMock.API.AssertNumberOfCalls(t, "WorkflowsTriggersList", 1)
			},
		},

		"list returns the error from the show more prompt": {
			CmdArgs: []string{},
			Setup: func(t *testing.T, ctx context.Context, clientsMock *shared.ClientsMock, clients *shared.ClientFactory) {
				appSelectTeardown = setupMockListAppSelection(installedProdApp)

				// Mock API responses
				triggerListRequestArgs = api.TriggerListRequest{
					AppID:  fakeAppID,
					Limit:  listFlags.triggerLimit,
					Cursor: "",
					Type:   listFlags.triggerType,
				}
				clientsMock.API.On("WorkflowsTriggersList", mock.Anything, mock.Anything, triggerListRequestArgs).Return(
					[]types.DeployedTrigger{
						createFakeTrigger(fakeTriggerID, fakeTriggerName, fakeAppID, "shortcut"),
					},
					"next-page",
					nil,
				)
				clientsMock.IO.On("ConfirmPrompt", mock.Anything, "Show more triggers?", mock.Anything).Return(false, errors.New("prompt error"))
				clientsMock.API.On("ListCollaborators", mock.Anything, mock.Anything, mock.Anything).Return([]types.SlackUser{}, nil)
				clientsMock.API.On("TriggerPermissionsList", mock.Anything, mock.Anything, mock.Anything).Return(types.PermissionEveryone, []string{}, nil)

				clientsMock.AddDefaultMocks()
			},
			Teardown: func() {
				appSelectTeardown()
			},
			ExpectedErrorStrings: []string{"prompt error"},
		},

		"list returns the error from the next page of triggers": {
			CmdArgs: []string{},
			Setup: func(t *testing.T, ctx context.Context, clientsMock *shared.ClientsMock, clients *shared.ClientFactory) {
				appSelectTeardown = setupMockListAppSelection(installedProdApp)

				// Mock API responses
				triggerListRequestArgs = api.TriggerListRequest{
					AppID:  fakeAppID,
					Limit:  listFlags.triggerLimit,
					Cursor: "",
					Type:   listFlags.triggerType,
				}
				clientsMock.API.On("WorkflowsTriggersList", mock.Anything, mock.Anything, triggerListRequestArgs).Return(
					[]types.DeployedTrigger{
						createFakeTrigger(fakeTriggerID, fakeTriggerName, fakeAppID, "shortcut"),
					},
					"next-page",
					nil,
				)
				clientsMock.IO.On("ConfirmPrompt", mock.Anything, "Show more triggers?", mock.Anything).Return(true, nil)
				nextPageRequestArgs := triggerListRequestArgs
				nextPageRequestArgs.Cursor = "next-page"
				clientsMock.API.On("WorkflowsTriggersList", mock.Anything, mock.Anything, nextPageRequestArgs).Return([]types.DeployedTrigger{}, "", errors.New("invalid_cursor"))
				clientsMock.API.On("ListCollaborators", mock.Anything, mock.Anything, mock.Anything).Return([]types.SlackUser{}, nil)
				clientsMock.API.On("TriggerPermissionsList", mock.Anything, mock.Anything, mock.Anything).Return(types.PermissionEveryone, []string{}, nil)

				clientsMock.AddDefaultMocks()
			},
			Teardown: func() {
				appSelectTeardown()
			},
			ExpectedErrorStrings: []string{"invalid_cursor"},
		},
	}, func(clients *shared.ClientFactory) *cobra.Command {
		cmd := NewListCommand(clients)
		cmd.PreRunE = func(cmd *cobra.Command, args []string) error { return nil }
		return cmd
	})
}

func Test_showMoreTriggers(t *testing.T) {
	tests := map[string]struct {
		pages          map[string][]types.DeployedTrigger
		nextCursors    map[string]string
		expectedCounts map[string]int
	}{
		"prints each page of triggers once": {
			pages: map[string][]types.DeployedTrigger{
				"page-2": {createFakeTrigger("Ft0002", "Second Page Trigger", fakeAppID, "shortcut")},
				"page-3": {createFakeTrigger("Ft0003", "Third Page Trigger", fakeAppID, "shortcut")},
			},
			nextCursors: map[string]string{
				"page-2": "page-3",
				"page-3": "",
			},
			expectedCounts: map[string]int{
				"Second Page Trigger": 1,
				"Third Page Trigger":  1,
			},
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := slackcontext.MockContext(t.Context())
			clientsMock := shared.NewClientsMock()
			clientsMock.IO.On("ConfirmPrompt", mock.Anything, "Show more triggers?", mock.Anything).Return(true, nil)
			for cursor, triggers := range tc.pages {
				clientsMock.API.On("WorkflowsTriggersList", mock.Anything, mock.Anything, mock.MatchedBy(func(args api.TriggerListRequest) bool {
					return args.Cursor == cursor
				})).Return(triggers, tc.nextCursors[cursor], nil)
			}
			clientsMock.API.On("ListCollaborators", mock.Anything, mock.Anything, mock.Anything).Return([]types.SlackUser{}, nil)
			clientsMock.API.On("TriggerPermissionsList", mock.Anything, mock.Anything, mock.Anything).Return(types.PermissionEveryone, []string{}, nil)
			clientsMock.AddDefaultMocks()
			clients := shared.NewClientFactory(clientsMock.MockClientFactory())
			output := &bytes.Buffer{}
			cmd := &cobra.Command{}
			cmd.SetOut(output)

			err := showMoreTriggers(ctx, cmd, clients, types.App{AppID: fakeAppID}, "page-2")
			assert.NoError(t, err)
			for text, count := range tc.expectedCounts {
				assert.Equal(t, count, strings.Count(output.String(), text), text)
			}
		})
	}
}

func setupMockListAppSelection(selectedApp prompts.SelectedApp) func() {
	appSelectMock := prompts.NewAppSelectMock()
	var originalPromptFunc = listAppSelectPromptFunc
	listAppSelectPromptFunc = appSelectMock.AppSelectPrompt
	appSelectMock.On("AppSelectPrompt", mock.Anything, mock.Anything, prompts.ShowAllEnvironments, prompts.ShowInstalledAppsOnly).Return(selectedApp, nil)
	return func() {
		listAppSelectPromptFunc = originalPromptFunc
	}
}
