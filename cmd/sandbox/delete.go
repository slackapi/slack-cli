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
		Long: `Permanently delete a sandbox and all of its data

Saved credentials for the sandbox and any apps for the sandbox in project files
are also removed`,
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

	// The auth used for the delete belongs to the deleted sandbox, so its token
	// was revoked with the sandbox. Skip listing the remaining sandboxes, which
	// is only extra information and would fail with the revoked token.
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

// cleanupDeletedSandbox removes local references to a deleted sandbox: the saved
// credentials for the sandbox team and any project apps installed to that team.
// Deleting the team on the backend already revokes its tokens and deletes its
// apps, so this only clears the local files the CLI reads to find logins and
// apps. The sandbox is already deleted at this point, so failures are reported
// as warnings instead of errors. Returns descriptions of the cleanup performed.
func cleanupDeletedSandbox(ctx context.Context, clients *shared.ClientFactory, sandboxID string) []string {
	var cleaned []string

	// Remove the saved sandbox credentials. Tokens are revoked by the backend.
	sandboxAuth, err := clients.Auth().AuthWithTeamID(ctx, sandboxID)
	switch {
	case err == nil:
		if _, err := clients.Auth().DeleteAuth(ctx, sandboxAuth); err != nil {
			clients.IO.PrintWarning(ctx, "Failed to log out of the deleted sandbox %s: %s", sandboxID, err.Error())
		} else {
			cleaned = append(cleaned, fmt.Sprintf("Logged out of the sandbox %s", sandboxAuth.TeamDomain))
		}
	case slackerror.Is(err, slackerror.ErrCredentialsNotFound):
		clients.IO.PrintDebug(ctx, "no saved credentials found for deleted sandbox %s", sandboxID)
	default:
		clients.IO.PrintWarning(ctx, "Failed to check credentials for the deleted sandbox %s: %s", sandboxID, err.Error())
	}

	// Remove any project apps saved for the sandbox team. Only run within a project
	// to avoid creating project files elsewhere.
	if exists, _ := clients.SDKConfig.Exists(); !exists {
		return cleaned
	}
	if removed, err := clients.AppClient().RemoveDeployed(ctx, sandboxID); err != nil {
		clients.IO.PrintWarning(ctx, "Failed to remove the deployed app for the deleted sandbox %s from project files: %s", sandboxID, err.Error())
	} else if !removed.IsNew() {
		cleaned = append(cleaned, fmt.Sprintf("Removed the app %s from project files", removed.AppID))
	}
	if removed, err := clients.AppClient().RemoveLocal(ctx, sandboxID); err != nil {
		clients.IO.PrintWarning(ctx, "Failed to remove the local app for the deleted sandbox %s from project files: %s", sandboxID, err.Error())
	} else if !removed.IsNew() {
		cleaned = append(cleaned, fmt.Sprintf("Removed the local app %s from project files", removed.AppID))
	}

	return cleaned
}
