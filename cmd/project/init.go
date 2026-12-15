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

package project

import (
	"context"
	"path/filepath"
	"strings"

	"github.com/slackapi/slack-cli/cmd/app"
	"github.com/slackapi/slack-cli/internal/pkg/create"
	"github.com/slackapi/slack-cli/internal/shared"
	"github.com/slackapi/slack-cli/internal/shared/types"
	"github.com/slackapi/slack-cli/internal/slackerror"
	"github.com/slackapi/slack-cli/internal/slacktrace"
	"github.com/slackapi/slack-cli/internal/style"
	"github.com/spf13/cobra"
)

// NewInitCommand returns a Cobra command to initialize projects with Slack CLI support
func NewInitCommand(clients *shared.ClientFactory) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "init [flags]",
		Short: "Initialize a project to work with the Slack CLI",
		Long: strings.Join([]string{
			"Initializes a project to support the Slack CLI.",
			"",
			"Adds a .slack directory with the following files:",
			"- " + filepath.Join("project-name", ".slack"),
			"- " + filepath.Join("project-name", ".slack", ".gitignore"),
			"- " + filepath.Join("project-name", ".slack", "config.json"),
			"- " + filepath.Join("project-name", ".slack", "hooks.json"),
			"",
			"Adds the Slack CLI hooks dependency to your project:",
			"- Deno:    Unsupported",
			"- Node.js: Updates package.json",
			"- Python:  Updates requirements.txt or pyproject.toml",
			"",
			"Installs your project dependencies when supported:",
			"- Deno:    Supported",
			"- Node.js: Supported",
			"- Python:  Supported",
			"",
			"Adds an existing app to your project (optional):",
			"- Uses the --app or --environment flag to add an existing app from app settings",
			"- Runs the command " + style.Commandf("app link", false),
		}, "\n"),
		Example: style.ExampleCommandsf([]style.ExampleCommand{
			{
				Meaning: "Initialize a project",
				Command: "init",
			},
			{
				Meaning: "Initialize a project with an existing app",
				Command: "init --app A0123456789 --team T0123456789 --environment local",
			},
		}),
		Args: cobra.MaximumNArgs(0),
		PreRunE: func(cmd *cobra.Command, args []string) error {
			return projectInitCommandPreRunE(clients, cmd, args)
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			return projectInitCommandRunE(clients, cmd, args)
		},
	}

	cmd.Flags().StringP("environment", "E", "", "environment to save existing app (local, deployed)")

	return cmd
}

// projectInitCommandPreRunE determines if the command is supported for a project
// and configures flags
func projectInitCommandPreRunE(clients *shared.ClientFactory, cmd *cobra.Command, args []string) error {
	clients.Config.SetFlags(cmd)
	if clients.Config.Flags.Changed("app") && !types.IsAppID(clients.Config.AppFlag) {
		return slackerror.New(slackerror.ErrInvalidAppFlag).
			WithMessage("The --app flag requires an app ID when used with init")
	}
	if clients.Config.Flags.Changed("environment") {
		environment := strings.ToLower(cmd.Flag("environment").Value.String())
		if environment != "local" && environment != "deployed" {
			return slackerror.New(slackerror.ErrMismatchedFlags).
				WithMessage("The --environment flag must be either 'local' or 'deployed'")
		}
	}
	return nil
}

// projectInitCommandRunE sets an app environment variable to given values
func projectInitCommandRunE(clients *shared.ClientFactory, cmd *cobra.Command, args []string) error {
	ctx := cmd.Context()

	clients.IO.PrintTrace(ctx, slacktrace.ProjectInitStarted)

	// Display header section
	clients.IO.PrintInfo(ctx, false, "\n%s", style.Sectionf(style.TextSection{
		Emoji: "nut_and_bolt",
		Text:  "Project Initialization",
		Secondary: []string{
			"Initializing the project to work with the Slack CLI",
		},
	}))

	// Get the current directory to use as the base for the project
	projectDirPath, err := clients.Os.Getwd()
	if err != nil {
		return slackerror.Wrap(err, slackerror.ErrAppDirectoryAccess)
	}

	// Install the project dependencies, such as .slack/ and runtime packages
	// Existing projects initialized always default to config.ManifestSourceLocal.
	_ = create.InstallProjectDependencies(ctx, clients, projectDirPath)

	if err := linkAppFromFlags(ctx, clients); err != nil {
		return err
	}

	printNextStepSection(ctx, clients, projectDirPath)

	clients.IO.PrintTrace(ctx, slacktrace.ProjectInitSuccess)

	return nil
}

// linkAppFromFlags adds an existing app to the project when the app or
// environment flag is provided, prompting for the app details not given. A
// failed link keeps the initialized project and suggests linking again.
func linkAppFromFlags(ctx context.Context, clients *shared.ClientFactory) error {
	if !clients.Config.Flags.Changed("app") && !clients.Config.Flags.Changed("environment") {
		return nil
	}
	app.LinkAppHeaderSection(ctx, clients)
	linkedApp := &types.App{}
	err := app.LinkExistingApp(ctx, clients, linkedApp)
	if err != nil {
		linkErr := slackerror.ToSlackError(err)
		remediation := "The project is initialized. Add an existing app with " + style.Commandf("app link", false)
		if linkErr.Remediation != "" {
			remediation = linkErr.Remediation + "\n" + remediation
		}
		return linkErr.WithRemediation("%s", remediation)
	}
	clients.IO.PrintInfo(ctx, false, "%s", style.Sectionf(style.TextSection{
		Emoji:     "house",
		Text:      "App",
		Secondary: app.FormatListSuccess([]types.App{*linkedApp}),
	}))
	return nil
}

// printNextStepSection outputs a section with next steps to get started with development
func printNextStepSection(ctx context.Context, clients *shared.ClientFactory, projectDirPath string) {
	var secondaryOutput []string

	// Output about the README.md
	if _, err := clients.Fs.Stat(filepath.Join(projectDirPath, "README.md")); !clients.Os.IsNotExist(err) {
		secondaryOutput = append(secondaryOutput, "Learn more about the project in the "+style.Highlight("README.md"))
	}

	// Output about general usage
	secondaryOutput = append(secondaryOutput,
		"Add an existing app to your project with "+style.Commandf("app link", true),
		"Start developing and see changes in real-time with "+style.Commandf("run", true),
		"When you're ready to deploy for production with "+style.Commandf("deploy", true),
	)

	clients.IO.PrintInfo(ctx, false, "%s", style.Sectionf(style.TextSection{
		Emoji:     "clipboard",
		Text:      "Next Steps",
		Secondary: secondaryOutput,
	}))
}
