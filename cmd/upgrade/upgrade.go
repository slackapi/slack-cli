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

package upgrade

import (
	"fmt"
	"strings"

	"github.com/slackapi/slack-cli/internal/experiment"
	"github.com/slackapi/slack-cli/internal/shared"
	"github.com/slackapi/slack-cli/internal/style"
	"github.com/slackapi/slack-cli/internal/update"
	"github.com/slackapi/slack-cli/internal/version"
	"github.com/spf13/cobra"
)

// checkForUpdatesFunc is a function pointer for tests to mock the checkForUpdates function
var checkForUpdatesFunc = checkForUpdates

const changelogURL = "https://docs.slack.dev/changelog"

func NewCommand(clients *shared.ClientFactory) *cobra.Command {
	return &cobra.Command{
		Use:     "upgrade",
		Aliases: []string{"update"},
		Short:   "Checks for available updates to the CLI or SDK",
		Long: strings.Join([]string{
			"Checks for available updates to the CLI or the SDKs of a project",
			"",
			"If there are any, then you will be prompted to upgrade",
			"",
			"In non-interactive environments (CI/CD, scripts, piped output),",
			"update checks still run but the auto-update prompt is skipped.",
			"To suppress update checks entirely on other commands, use",
			"--skip-update or set SLACK_SKIP_UPDATE.",
			"",
			"With the auto-update experiment, a Slack CLI from the installation",
			"scripts updates without a prompt, in non-interactive environments too.",
			"",
			fmt.Sprintf(`The changelog can be found at {{LinkText "%s"}}`, changelogURL),
		}, "\n"),
		Example: style.ExampleCommandsf([]style.ExampleCommand{
			{Command: "upgrade", Meaning: "Check for any available updates"},
		}),
		RunE: func(cmd *cobra.Command, args []string) error {
			return checkForUpdatesFunc(clients, cmd)
		},
	}
}

// checkForUpdates will check for CLI/SDK updates and print a notice for each update, which can prompt to install it.
// When no updates are available, it prints a message that everything is up-to-date.
func checkForUpdates(clients *shared.ClientFactory, cmd *cobra.Command) error {
	ctx := cmd.Context()
	updateNotification := update.New(clients, version.Raw())

	// Force an update check that is blocking and synchronous
	checkErr := updateNotification.CheckForUpdate(ctx, true)

	var err error
	if clients.Config.WithExperimentOn(experiment.AutoUpdate) {
		err = updateNotification.InstallUpdates(cmd)
	} else {
		err = updateNotification.PrintAndPromptUpdates(cmd)
	}
	if err != nil {
		return err
	}
	if checkErr != nil {
		return checkErr
	}
	if updateNotification.HasUpdate() {
		return nil
	}

	if clients.SDKConfig.Hooks.CheckUpdate.IsAvailable() {
		cmd.Printf("%s You are using the latest Slack CLI and SDK versions\n", style.Green("✔"))
	} else {
		cmd.Printf("%s You are using the latest Slack CLI version\n", style.Green("✔"))
	}

	return nil
}
