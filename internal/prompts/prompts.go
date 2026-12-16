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
	"context"

	"github.com/slackapi/slack-cli/internal/shared"
	"github.com/slackapi/slack-cli/internal/shared/types"
)

// Client implements shared.Prompts with the interactive prompts in this package
type Client struct{}

// NewClient returns the prompts that the ClientFactory uses outside of tests
func NewClient() *Client {
	return &Client{}
}

// AppSelectPrompt calls the package AppSelectPrompt
func (c *Client) AppSelectPrompt(
	ctx context.Context,
	clients *shared.ClientFactory,
	environment types.AppEnvironmentType,
	status types.AppInstallStatus,
	opts ...types.AppSelectOption,
) (types.SelectedApp, error) {
	return AppSelectPrompt(ctx, clients, environment, status, opts...)
}

// PromptTeamSlackAuth calls the package PromptTeamSlackAuth
func (c *Client) PromptTeamSlackAuth(
	ctx context.Context,
	clients *shared.ClientFactory,
	promptText string,
	promptConfig *types.PromptTeamSlackAuthConfig,
) (*types.SlackAuth, error) {
	return PromptTeamSlackAuth(ctx, clients, promptText, promptConfig)
}
