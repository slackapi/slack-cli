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

	"github.com/slackapi/slack-cli/internal/shared"
	"github.com/slackapi/slack-cli/internal/shared/types"
	"github.com/slackapi/slack-cli/internal/slackcontext"
	"github.com/slackapi/slack-cli/internal/slackerror"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func Test_NewClient(t *testing.T) {
	var prompts shared.Prompts = NewClient()
	assert.NotNil(t, prompts)
}

func Test_Client_AppSelectPrompt(t *testing.T) {
	ctx := slackcontext.MockContext(t.Context())
	clientsMock := shared.NewClientsMock()
	clientsMock.AddDefaultMocks()
	clients := shared.NewClientFactory(clientsMock.MockClientFactory())
	clients.Config.AppFlag = "deploy"

	selected, err := NewClient().AppSelectPrompt(ctx, clients, types.ShowLocalOnly, types.ShowAllApps)
	require.Error(t, err)
	assert.Equal(t, slackerror.ErrDeployedAppNotSupported, slackerror.ToSlackError(err).Code)
	assert.Equal(t, types.SelectedApp{}, selected)
}

func Test_Client_PromptTeamSlackAuth(t *testing.T) {
	ctx := slackcontext.MockContext(t.Context())
	expected := types.SlackAuth{Token: team1Token, TeamID: team1TeamID, TeamDomain: team1TeamDomain}
	clientsMock := shared.NewClientsMock()
	clientsMock.Auth.On(Auths, mock.Anything).Return([]types.SlackAuth{expected}, nil)
	clientsMock.AddDefaultMocks()
	clients := shared.NewClientFactory(clientsMock.MockClientFactory())

	auth, err := NewClient().PromptTeamSlackAuth(ctx, clients, "Select a team", nil)
	require.NoError(t, err)
	assert.Equal(t, expected, *auth)
	clientsMock.IO.AssertNotCalled(t, SelectPrompt)
}
