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

package shared

import (
	"testing"

	"github.com/slackapi/slack-cli/internal/shared/types"
	"github.com/slackapi/slack-cli/internal/slackcontext"
	"github.com/slackapi/slack-cli/internal/slackerror"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func Test_PromptsMock_AppSelectPrompt(t *testing.T) {
	ctx := slackcontext.MockContext(t.Context())
	clientsMock := NewClientsMock()
	clients := NewClientFactory(clientsMock.MockClientFactory())
	expected := types.SelectedApp{App: types.App{AppID: "A0123456789"}}
	clientsMock.Prompts.On("AppSelectPrompt", mock.Anything, mock.Anything, types.ShowLocalOnly, types.ShowInstalledAppsOnly).
		Return(expected, nil)

	selected, err := clients.Prompts.AppSelectPrompt(ctx, clients, types.ShowLocalOnly, types.ShowInstalledAppsOnly)
	require.NoError(t, err)
	assert.Equal(t, expected, selected)
	clientsMock.Prompts.AssertExpectations(t)
}

func Test_PromptsMock_PromptTeamSlackAuth(t *testing.T) {
	config := &types.PromptTeamSlackAuthConfig{HelpText: "Choose a team"}
	tests := map[string]struct {
		auth         *types.SlackAuth
		err          error
		expectedAuth *types.SlackAuth
		expectedErr  error
	}{
		"returns the mocked team auth": {
			auth:         &types.SlackAuth{TeamID: "T0123456789", TeamDomain: "example"},
			expectedAuth: &types.SlackAuth{TeamID: "T0123456789", TeamDomain: "example"},
		},
		"returns the mocked error with a nil team auth": {
			err:         slackerror.New(slackerror.ErrPrompt),
			expectedErr: slackerror.New(slackerror.ErrPrompt),
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := slackcontext.MockContext(t.Context())
			clientsMock := NewClientsMock()
			clients := NewClientFactory(clientsMock.MockClientFactory())
			var auth any = tc.auth
			if tc.auth == nil {
				auth = nil
			}
			clientsMock.Prompts.On("PromptTeamSlackAuth", mock.Anything, mock.Anything, "Select a team", config).
				Return(auth, tc.err)

			actual, err := clients.Prompts.PromptTeamSlackAuth(ctx, clients, "Select a team", config)
			assert.Equal(t, tc.expectedErr, err)
			assert.Equal(t, tc.expectedAuth, actual)
			clientsMock.Prompts.AssertExpectations(t)
		})
	}
}
