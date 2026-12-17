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
	"github.com/slackapi/slack-cli/internal/style"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestPromptTeamSlackAuth(t *testing.T) {
	team1Auth := types.SlackAuth{Token: team1Token, TeamID: team1TeamID, TeamDomain: team1TeamDomain}
	team2Auth := types.SlackAuth{Token: team2Token, TeamID: team2TeamID, TeamDomain: team2TeamDomain}
	tests := map[string]struct {
		auths          []types.SlackAuth
		authsErr       error
		promptConfig   *types.PromptTeamSlackAuthConfig
		selectResponse iostreams.SelectPromptResponse
		selectErr      error
		expectedAuth   types.SlackAuth
		expectedErr    error
		expectedHelp   string
		expectedLabels []string
	}{
		"selects the only authenticated account without a prompt": {
			auths:        []types.SlackAuth{team1Auth},
			expectedAuth: team1Auth,
		},
		"returns the error when the saved accounts cannot be read": {
			authsErr:    slackerror.New(slackerror.ErrCredentialsNotFound),
			expectedErr: slackerror.New(slackerror.ErrCredentialsNotFound),
		},
		"selects the account chosen from a prompt sorted by team domain": {
			auths:          []types.SlackAuth{team2Auth, team1Auth},
			promptConfig:   &types.PromptTeamSlackAuthConfig{HelpText: "Choose a team"},
			selectResponse: iostreams.SelectPromptResponse{Prompt: true, Index: 1},
			expectedAuth:   team2Auth,
			expectedHelp:   "Choose a team",
			expectedLabels: []string{
				style.TeamSelectLabel(team1TeamDomain, team1TeamID),
				style.TeamSelectLabel(team2TeamDomain, team2TeamID),
			},
		},
		"selects the account that matches the team ID from a flag": {
			auths:          []types.SlackAuth{team1Auth, team2Auth},
			selectResponse: iostreams.SelectPromptResponse{Flag: true, Option: team2TeamID},
			expectedAuth:   team2Auth,
		},
		"selects the account that matches the team domain from a flag": {
			auths:          []types.SlackAuth{team1Auth, team2Auth},
			selectResponse: iostreams.SelectPromptResponse{Flag: true, Option: team1TeamDomain},
			expectedAuth:   team1Auth,
		},
		"errors when the team domain from a flag matches more than one account": {
			auths: []types.SlackAuth{
				team1Auth,
				{Token: team2Token, TeamID: team2TeamID, TeamDomain: team1TeamDomain},
			},
			selectResponse: iostreams.SelectPromptResponse{Flag: true, Option: team1TeamDomain},
			expectedErr: slackerror.New(slackerror.ErrMissingAppTeamID).
				WithMessage("The team cannot be determined by team domain").
				WithRemediation("Provide the team ID for the installed app"),
		},
		"errors when the team from a flag matches no account": {
			auths:          []types.SlackAuth{team1Auth, team2Auth},
			selectResponse: iostreams.SelectPromptResponse{Flag: true, Option: "T3"},
			expectedErr:    slackerror.New(slackerror.ErrCredentialsNotFound),
		},
		"returns the error from the select prompt": {
			auths:       []types.SlackAuth{team1Auth, team2Auth},
			selectErr:   slackerror.New(slackerror.ErrPrompt),
			expectedErr: slackerror.New(slackerror.ErrPrompt),
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := slackcontext.MockContext(t.Context())
			clientsMock := shared.NewClientsMock()
			clientsMock.Auth.On(Auths, mock.Anything).Return(tc.auths, tc.authsErr)
			clientsMock.IO.On(SelectPrompt, mock.Anything, "Select a team", mock.Anything, mock.Anything).
				Return(tc.selectResponse, tc.selectErr)
			clientsMock.AddDefaultMocks()
			clients := shared.NewClientFactory(clientsMock.MockClientFactory())

			auth, err := PromptTeamSlackAuth(ctx, clients, "Select a team", tc.promptConfig)

			if tc.expectedErr != nil {
				assert.Equal(t, tc.expectedErr, err)
				assert.Equal(t, types.SlackAuth{}, *auth)
				clientsMock.Auth.AssertNotCalled(t, "SetSelectedAuth", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.expectedAuth, *auth)
			clientsMock.Auth.AssertCalled(t, "SetSelectedAuth", mock.Anything, tc.expectedAuth, clients.Config, clients.Os)
			if len(tc.auths) == 1 {
				clientsMock.IO.AssertNotCalled(t, SelectPrompt)
			}
			if tc.expectedLabels != nil {
				clientsMock.IO.AssertCalled(t, SelectPrompt, mock.Anything, "Select a team", tc.expectedLabels, mock.MatchedBy(func(config iostreams.SelectPromptConfig) bool {
					return config.Required && config.Help == tc.expectedHelp && len(config.Options) == len(tc.expectedLabels)
				}))
			}
		})
	}
}
