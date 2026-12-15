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

package sandbox

import (
	"context"
	"fmt"

	"github.com/slackapi/slack-cli/internal/iostreams"
	"github.com/slackapi/slack-cli/internal/shared"
	"github.com/slackapi/slack-cli/internal/slackerror"
	"github.com/slackapi/slack-cli/internal/style"
	"github.com/spf13/cobra"
)

type deleteFlags struct {
	sandboxID string
	force     bool
}

var deleteCmdFlags deleteFlags

func NewDeleteCommand(clients *shared.ClientFactory) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "delete [flags]",
		Short: "Delete a developer sandbox",
		Long:  `Permanently delete a sandbox and all of its data`,
		Example: style.ExampleCommandsf([]style.ExampleCommand{
			{Command: "sandbox delete --sandbox-id E0123456", Meaning: "Delete a sandbox identified by its team ID"},
		}),
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runDeleteCommand(cmd, clients)
		},
	}

	cmd.Flags().StringVar(&deleteCmdFlags.sandboxID, "sandbox-id", "", "Sandbox team ID to delete")
	cmd.Flags().BoolVar(&deleteCmdFlags.force, "force", false, "Skip confirmation prompt")

	return cmd
}

func runDeleteCommand(cmd *cobra.Command, clients *shared.ClientFactory) error {
	ctx := cmd.Context()

	auth, err := getSandboxAuth(ctx, clients)
	if err != nil {
		return err
	}

	sandboxID := deleteCmdFlags.sandboxID
	if sandboxID == "" {
		sandboxID, err = clients.IO.InputPrompt(
			ctx,
			"Enter the ID of the sandbox",
			iostreams.InputPromptConfig{
				Required: true,
			},
		)
		if err != nil {
			return err
		}
	}

	skipConfirm := deleteCmdFlags.force
	if !skipConfirm {
		clients.IO.PrintInfo(ctx, false, "\n%s", style.Sectionf(style.TextSection{
			Emoji: "warning",
			Text:  style.Bold(" Danger zone"),
			Secondary: []string{
				fmt.Sprintf("Sandbox (%s) and all of its data will be permanently deleted", sandboxID),
				"This cannot be undone",
			},
		}))

		proceed, err := clients.IO.ConfirmPrompt(ctx, "Are you sure you want to delete the sandbox?", iostreams.ConfirmPromptConfig{
			Default: false,
			Flag:    cmd.Flags().Lookup("force"),
		})
		if err != nil {
			if slackerror.Is(err, slackerror.ErrProcessInterrupted) {
				clients.IO.SetExitCode(iostreams.ExitCancel)
			}
			return err
		}
		if !proceed {
			clients.IO.PrintInfo(ctx, false, "\n%s", style.Sectionf(style.TextSection{
				Emoji: "thumbs_up",
				Text:  "Deletion cancelled",
			}))
			return nil
		}
	}

	if err := clients.API().DeleteSandbox(ctx, auth.Token, sandboxID); err != nil {
		return err
	}

	secondary := []string{
		"Sandbox " + sandboxID + " has been permanently deleted",
	}
	secondary = append(secondary, cleanupDeletedSandbox(ctx, clients, sandboxID)...)

	clients.IO.PrintInfo(ctx, false, "\n%s", style.Sectionf(style.TextSection{
		Emoji:     "white_check_mark",
		Text:      "Sandbox Deleted",
		Secondary: secondary,
	}))

	// The sandbox's own token was revoked with the sandbox, so listing would fail
	if auth.TeamID == sandboxID {
		clients.IO.PrintDebug(ctx, "skipping the sandbox list because the auth for the deleted sandbox %s was used", sandboxID)
		return nil
	}

	err = printSandboxes(cmd, clients, auth.Token, auth)
	if err != nil {
		return err
	}

	return nil
}

// cleanupDeletedSandbox removes the saved login and project apps for a deleted
// sandbox. The backend already revoked its tokens, so nothing is revoked here.
// The sandbox is gone either way, so failures are warnings, not errors.
func cleanupDeletedSandbox(ctx context.Context, clients *shared.ClientFactory, sandboxID string) []string {
	var cleaned []string

	sandboxAuth, err := clients.Auth().AuthWithTeamID(ctx, sandboxID)
	switch {
	case err == nil:
		if _, err := clients.Auth().DeleteAuth(ctx, sandboxAuth); err != nil {
			clients.IO.PrintWarning(ctx, "Failed to log out of the deleted sandbox %s: %s", sandboxID, err.Error())
		} else {
			cleaned = append(cleaned, "Logged out of the sandbox")
		}
	case slackerror.Is(err, slackerror.ErrCredentialsNotFound):
		// Not logged in to the sandbox, so there's nothing to remove
	default:
		clients.IO.PrintWarning(ctx, "Failed to check credentials for the deleted sandbox %s: %s", sandboxID, err.Error())
	}

	// Removing apps writes the project apps files in the working directory, so skip it outside the project root
	exists, _ := clients.SDKConfig.Exists()
	if wd, _ := clients.Os.Getwd(); !exists || wd != clients.SDKConfig.WorkingDirectory {
		return cleaned
	}
	if removed, err := clients.AppClient().RemoveDeployed(ctx, sandboxID); err != nil {
		clients.IO.PrintWarning(ctx, "Failed to remove the deployed app for deleted sandbox %s from project files: %s", sandboxID, err.Error())
	} else if !removed.IsNew() {
		cleaned = append(cleaned, fmt.Sprintf("Removed app %s from project files", removed.AppID))
	}
	if removed, err := clients.AppClient().RemoveLocal(ctx, sandboxID); err != nil {
		clients.IO.PrintWarning(ctx, "Failed to remove the local app for deleted sandbox %s from project files: %s", sandboxID, err.Error())
	} else if !removed.IsNew() {
		cleaned = append(cleaned, fmt.Sprintf("Removed local app %s from project files", removed.AppID))
	}

	return cleaned
}
