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
	"context"

	"github.com/slackapi/slack-cli/internal/shared/types"
	"github.com/stretchr/testify/mock"
)

// PromptsMock mocks the Prompts interface for testing
type PromptsMock struct {
	mock.Mock
}

// AppSelectPrompt records the call and returns the mocked app selection.
// The options aren't recorded, so expectations match on the other arguments.
func (m *PromptsMock) AppSelectPrompt(
	ctx context.Context,
	clients *ClientFactory,
	environment types.AppEnvironmentType,
	status types.AppInstallStatus,
	opts ...types.AppSelectOption,
) (types.SelectedApp, error) {
	args := m.Called(ctx, clients, environment, status)
	return args.Get(0).(types.SelectedApp), args.Error(1)
}

// PromptTeamSlackAuth records the call and returns the mocked team auth
func (m *PromptsMock) PromptTeamSlackAuth(
	ctx context.Context,
	clients *ClientFactory,
	promptText string,
	promptConfig *types.PromptTeamSlackAuthConfig,
) (*types.SlackAuth, error) {
	args := m.Called(ctx, clients, promptText, promptConfig)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*types.SlackAuth), args.Error(1)
}
