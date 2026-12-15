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

package manifest

import (
	"github.com/slackapi/slack-cli/internal/app"
	"github.com/slackapi/slack-cli/internal/cmdutil"
	"github.com/slackapi/slack-cli/internal/config"
	"github.com/slackapi/slack-cli/internal/manifest"
	"github.com/slackapi/slack-cli/internal/shared"
	"github.com/slackapi/slack-cli/internal/shared/types"
	"github.com/slackapi/slack-cli/internal/style"
	"github.com/slackapi/slack-cli/internal/tracer"
	"github.com/spf13/cobra"
)

var manifestSyncFunc = manifest.Sync

func NewSyncCommand(clients *shared.ClientFactory) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "sync",
		Short: "Sync the app manifest between project and app settings",
		Long:  "Compare the local project manifest with app settings, resolve differences, and sync both to the same state.",
		Example: style.ExampleCommandsf([]style.ExampleCommand{
			{Command: "manifest sync", Meaning: "Sync project manifest with app settings"},
			{Command: "manifest sync --manifest-source=local", Meaning: "Push project manifest to app settings without prompting"},
			{Command: "manifest sync --manifest-source=remote", Meaning: "Pull app settings to project manifest without prompting"},
		}),
		Args: cobra.NoArgs,
		PreRunE: func(cmd *cobra.Command, args []string) error {
			if err := cmdutil.ValidateManifestSourceFlag(clients); err != nil {
				return err
			}
			return cmdutil.IsValidProjectDirectory(clients)
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			ctx, span := tracer.Start(ctx, "cmd.manifest.sync")
			defer span.End()

			selection, err := clients.Prompts.AppSelectPrompt(ctx, clients, types.ShowAllEnvironments, types.ShowInstalledAppsOnly)
			if err != nil {
				return err
			}

			clients.Config.ManifestEnv = app.SetManifestEnvTeamVars(clients.Config.ManifestEnv, selection.App.TeamDomain, selection.App.IsDev)

			_, err = manifestSyncFunc(ctx, clients, selection.App, selection.Auth)
			return err
		},
	}
	cmd.Flags().StringVar(&clients.Config.ManifestSourceFlag, "manifest-source", "", "resolve manifest differences using this source ("+string(config.ManifestSourceLocal)+" or "+string(config.ManifestSourceRemote)+")")
	return cmd
}
