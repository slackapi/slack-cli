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
)

// Prompts are the interactive prompts that commands use to ask for input.
//
// The default implementation lives in the prompts package, which imports this
// package, so it's set on the ClientFactory by the root command and replaced
// with a PromptsMock in tests.
type Prompts interface {
	// AppSelectPrompt asks for an app that matches the environment and install status
	AppSelectPrompt(
		ctx context.Context,
		clients *ClientFactory,
		environment types.AppEnvironmentType,
		status types.AppInstallStatus,
		opts ...types.AppSelectOption,
	) (types.SelectedApp, error)

	// PromptTeamSlackAuth asks for a team that the user is logged in to, and picks the only one without a prompt
	PromptTeamSlackAuth(
		ctx context.Context,
		clients *ClientFactory,
		promptText string,
		promptConfig *types.PromptTeamSlackAuthConfig,
	) (*types.SlackAuth, error)
}
