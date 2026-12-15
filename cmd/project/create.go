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
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/slackapi/slack-cli/cmd/app"
	"github.com/slackapi/slack-cli/internal/config"
	"github.com/slackapi/slack-cli/internal/iostreams"
	"github.com/slackapi/slack-cli/internal/manifest"
	"github.com/slackapi/slack-cli/internal/pkg/create"
	"github.com/slackapi/slack-cli/internal/shared"
	"github.com/slackapi/slack-cli/internal/shared/types"
	"github.com/slackapi/slack-cli/internal/slackerror"
	"github.com/slackapi/slack-cli/internal/slacktrace"
	"github.com/slackapi/slack-cli/internal/style"
	"github.com/spf13/cobra"
)

// Flags
var createAppNameFlag string
var createEnvironmentFlag string
var createGitBranchFlag string
var createListFlag bool
var createSubdirFlag string
var createTemplateURLFlag string

// Handle to client's create function used for testing
// TODO - Find best practice, such as using an Interface and Struct to create a client
var CreateFunc = create.Create

// promptObject describes the Github app template
type promptObject struct {
	Title       string // "Reverse string"
	Repository  string // "slack-samples/reverse-string"
	Description string // "A function that reverses a given string"
	Subdir      string // "agents/hello-world" - subdirectory within the repository
}

const viewMoreSamples = "slack-cli#view-more-samples"

func NewCreateCommand(clients *shared.ClientFactory) *cobra.Command {
	cmd := &cobra.Command{
		SuggestFor: []string{"new"},
		Use:        "create [name | agent <name>] [flags]",
		Short:      "Create a new Slack project",
		Long: `Create a new Slack project on your local machine from an optional template.

The 'agent' argument is a shortcut to create an AI Agent app. If you want to
name your app 'agent' (not create an AI Agent), use the --name flag instead.`,
		Example: style.ExampleCommandsf([]style.ExampleCommand{
			{Command: "create my-project", Meaning: "Create a new project from a template"},
			{Command: "create agent my-agent-app", Meaning: "Create a new AI Agent app"},
			{Command: "create my-project -t slack-samples/deno-hello-world", Meaning: "Start a new project from a specific template"},
			{Command: "create --name my-project", Meaning: "Create a project named 'my-project'"},
			{Command: "create my-project -t org/monorepo --subdir apps/my-app", Meaning: "Create from a subdirectory of a template"},
			{Command: "create . -t slack-samples/bolt-js-starter-template", Meaning: "Create a project in the current empty directory"},
			{Command: "create my-project -t slack-samples/bolt-js-starter-template --app A0123456789 --environment local", Meaning: "Create from template and link to an existing app"},
		}),
		Args: cobra.MaximumNArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			clients.Config.SetFlags(cmd)
			return runCreateCommand(clients, cmd, args)
		},
	}

	// Add flags
	cmd.Flags().StringVarP(&createTemplateURLFlag, "template", "t", "", "template URL for your app")
	cmd.Flags().StringVarP(&createGitBranchFlag, "branch", "b", "", "name of git branch to checkout")
	cmd.Flags().StringVarP(&createAppNameFlag, "name", "n", "", "name for your app (overrides the name argument)")
	cmd.Flags().BoolVar(&createListFlag, "list", false, "list available app templates")
	cmd.Flags().StringVar(&createSubdirFlag, "subdir", "", "subdirectory in the template to use as project")
	cmd.Flags().StringVarP(&createEnvironmentFlag, "environment", "E", "", "environment to save existing app (local, deployed)")

	return cmd
}

func runCreateCommand(clients *shared.ClientFactory, cmd *cobra.Command, args []string) error {
	ctx := cmd.Context()

	// Get optional app name passed as an arg and check for category shortcuts
	appPathArg := ""
	categoryShortcut := ""
	templateFlagProvided := cmd.Flags().Changed("template")
	nameFlagProvided := cmd.Flags().Changed("name")

	if len(args) > 0 {
		switch args[0] {
		case "samples", "create":
			// These are special commands, not app names
		case "agent":
			// Only treat as shortcut if --template flag is not provided
			if !templateFlagProvided {
				// Shortcut to AI apps category
				categoryShortcut = "agent"
				// Check if a second argument was provided as the app name
				if len(args) > 1 {
					appPathArg = args[1]
				}
			} else {
				// When --template is provided, "agent" is the app name
				appPathArg = args[0]
			}
		default:
			appPathArg = args[0]
		}
	}

	// List templates and exit early if the --list flag is set
	if createListFlag {
		return listTemplates(ctx, clients, categoryShortcut)
	}

	// --subdir requires --template
	if cmd.Flags().Changed("subdir") && !templateFlagProvided {
		return slackerror.New(slackerror.ErrMismatchedFlags).
			WithMessage("The --subdir flag requires the --template flag")
	}

	// --app must be an app ID when used with create
	appFlagProvided := clients.Config.AppFlag != ""
	if appFlagProvided && !types.IsAppID(clients.Config.AppFlag) {
		return slackerror.New(slackerror.ErrInvalidAppFlag).
			WithMessage("The --app flag requires an app ID when used with create")
	}

	// --app requires --template
	if appFlagProvided && !templateFlagProvided {
		return slackerror.New(slackerror.ErrMismatchedFlags).
			WithMessage("The --app flag requires the --template flag when used with create")
	}

	// --environment requires --app and must be "local" or "deployed"
	if cmd.Flags().Changed("environment") {
		if !appFlagProvided {
			return slackerror.New(slackerror.ErrMismatchedFlags).
				WithMessage("The --environment flag requires the --app flag when used with create")
		}
		if !types.IsAppFlagEnvironment(createEnvironmentFlag) {
			return slackerror.New(slackerror.ErrMismatchedFlags).
				WithMessage("The --environment flag must be either 'local' or 'deployed'")
		}
	}

	// Collect the template URL or select a starting template
	template, err := promptTemplateSelection(cmd, clients, categoryShortcut)
	if err != nil {
		return err
	}

	// --name flag overrides the manifest display name but preserves any path
	// from the positional argument. When no positional arg is given (e.g.
	// "slack create --name APPPP"), the name flag also becomes the directory
	// path since there's nothing else to derive it from.
	displayName := ""
	if nameFlagProvided {
		displayName = createAppNameFlag
		if appPathArg == "" {
			appPathArg = createAppNameFlag
		}
	}

	// Prompt for app name if not provided via flag or argument
	if appPathArg == "" {
		if clients.IO.IsTTY() {
			defaultName := generateRandomAppName()
			name, err := clients.IO.InputPrompt(ctx, "Name your app:", iostreams.InputPromptConfig{
				Placeholder: defaultName,
			})
			if err != nil {
				return err
			}
			if name != "" {
				appPathArg = name
			} else {
				appPathArg = defaultName
			}
		} else {
			appPathArg = generateRandomAppName()
		}
	}

	subdir := createSubdirFlag
	if subdir == "" {
		subdir = template.GetSubdir()
	}
	createArgs := create.CreateArgs{
		AppPath:     appPathArg,
		DisplayName: displayName,
		Template:    template,
		GitBranch:   createGitBranchFlag,
		Subdir:      subdir,
	}
	clients.EventTracker.SetAppTemplate(template.GetTemplatePath())

	appDirPath, err := CreateFunc(ctx, clients, createArgs)
	if err != nil {
		if installErr, ok := err.(*slackerror.Error); appFlagProvided && ok && installErr.Code == slackerror.ErrProjectDependencyInstall {
			link := "app link --app " + clients.Config.AppFlag
			if createEnvironmentFlag != "" {
				link += " --environment " + createEnvironmentFlag
			}
			return installErr.
				AppendRemediation("The app was not linked. After installing dependencies, run " + style.Commandf(link, false) + ".").
				AppendRemediation("If you want to copy app settings to manifest.json, run " + style.Commandf("manifest sync --manifest-source=remote", false) + ".")
		}
		return err
	}

	if appFlagProvided {
		absProjectPath, err := filepath.Abs(appDirPath)
		if err != nil {
			return slackerror.Wrap(err, slackerror.ErrAppDirectoryAccess)
		}
		originalDir, err := clients.Os.Getwd()
		if err != nil {
			return slackerror.Wrap(err, slackerror.ErrAppDirectoryAccess)
		}
		if err := os.Chdir(absProjectPath); err != nil {
			return slackerror.Wrap(err, slackerror.ErrAppDirectoryAccess)
		}
		defer func() {
			_ = os.Chdir(originalDir)
		}()
		linkedApp := &types.App{}
		if err := app.LinkExistingApp(ctx, clients, linkedApp); err != nil {
			return err
		}
		clients.IO.PrintInfo(ctx, false, "%s", style.Sectionf(style.TextSection{
			Emoji:     "house",
			Text:      "App",
			Secondary: app.FormatListSuccess([]types.App{*linkedApp}),
		}))

		// Fetch remote manifest and write it to the local project.
		// Only sync for local-source projects since others don't use manifest.json.
		manifestSource, err := clients.Config.ProjectConfig.GetManifestSource(ctx)
		if err != nil {
			clients.IO.PrintDebug(ctx, "Failed to get manifest source for manifest sync: %s", err)
		}
		if manifestSource.Equals(config.ManifestSourceLocal) {
			syncRemedy := "  Run %s to sync manually"
			syncRemedyCmd := style.Commandf("manifest sync --manifest-source=remote", false)
			if auth, err := clients.Auth().AuthWithTeamID(ctx, linkedApp.TeamID); err != nil {
				clients.IO.PrintWarning(ctx, "Failed to resolve auth for manifest sync: %s", err)
				clients.IO.PrintInfo(ctx, false, syncRemedy, syncRemedyCmd)
			} else if remoteManifest, err := clients.AppClient().Manifest.GetManifestRemote(ctx, auth.Token, linkedApp.AppID); err != nil {
				clients.IO.PrintWarning(ctx, "Failed to fetch manifest from app settings: %s", err)
				clients.IO.PrintInfo(ctx, false, syncRemedy, syncRemedyCmd)
			} else {
				appManifest := remoteManifest.AppManifest
				if linkedApp.IsDev {
					appManifest = manifest.StripDevLocalSuffix(appManifest)
				}
				writeResult, err := manifest.WriteManifestLocal(clients.Fs, absProjectPath, appManifest)
				if err != nil {
					clients.IO.PrintWarning(ctx, "Failed to write manifest to project: %s", err)
					clients.IO.PrintInfo(ctx, false, syncRemedy, syncRemedyCmd)
				} else if writeResult.Written {
					lines := []string{fmt.Sprintf("%s Updated manifest.json from app settings", style.Green("✓"))}
					if writeResult.Warning != "" {
						lines = append(lines, fmt.Sprintf("%s %s", style.Yellow("!"), writeResult.Warning))
					}
					printCreateManifestSection(ctx, clients, lines...)
					// Hash the remote manifest as exported, since install compares against the export.
					hash, err := clients.Config.ProjectConfig.Cache().NewManifestHash(ctx, remoteManifest.AppManifest)
					if err != nil {
						clients.IO.PrintDebug(ctx, "Failed to hash manifest for app %s: %s", linkedApp.AppID, err)
					} else if err := clients.Config.ProjectConfig.Cache().SetManifestHash(ctx, linkedApp.AppID, hash); err != nil {
						clients.IO.PrintDebug(ctx, "Failed to cache manifest hash for app %s: %s", linkedApp.AppID, err)
					}
				} else {
					printCreateManifestSection(ctx, clients,
						"Skipped copying app settings to the project: no manifest.json found in the project root",
						"Your project manifest is managed elsewhere (e.g. manifest.ts), so no changes were made",
					)
				}
			}
		}
	}

	printCreateSuccess(ctx, clients, appDirPath)
	return nil
}

func printCreateManifestSection(ctx context.Context, clients *shared.ClientFactory, lines ...string) {
	clients.IO.PrintInfo(ctx, false, "%s", style.Sectionf(style.TextSection{
		Emoji:     "books",
		Text:      "App Manifest",
		Secondary: lines,
	}))
}

// printCreateSuccess outputs an informative message after creating a new app
func printCreateSuccess(ctx context.Context, clients *shared.ClientFactory, appPath string) {
	// Check if this is a Deno project to conditionally enable some features
	var isDenoProject = false
	if clients.Runtime != nil {
		isDenoProject = strings.Contains(strings.ToLower(clients.Runtime.Name()), "deno")
	}

	// Include documentation and information about ROSI for deno apps
	if isDenoProject {
		clients.IO.PrintInfo(ctx, false, "%s", style.Sectionf(style.TextSection{
			Emoji: "compass",
			Text:  "Explore the documentation to learn more",
			Secondary: []string{
				"Read the README.md or peruse the docs over at " + style.Highlight("https://docs.slack.dev/tools/deno-slack-sdk"),
				"Find available commands and usage info with " + style.Commandf("help", false),
			},
		}))

		var secondaryOutput []string
		if appPath != "." {
			secondaryOutput = append(secondaryOutput, "Change into your project directory with "+style.CommandText(fmt.Sprintf("cd %s%s", appPath, string(filepath.Separator))))
		}
		secondaryOutput = append(secondaryOutput,
			"Develop locally and see changes in real-time with "+style.Commandf("run", true),
			"When you're ready to deploy for production with "+style.Commandf("deploy", true),
		)
		clients.IO.PrintInfo(ctx, false, "%s", style.Sectionf(style.TextSection{
			Emoji:     "clipboard",
			Text:      "Follow the steps below to begin development",
			Secondary: secondaryOutput,
		}))
	} else {
		var secondaryOutput []string

		// Output about the README.md
		if _, err := clients.Fs.Stat(filepath.Join(appPath, "README.md")); !clients.Os.IsNotExist(err) {
			secondaryOutput = append(secondaryOutput, "Learn more about the project in the "+style.Highlight("README.md"))
		}

		// Output about general usage
		if appPath != "." {
			secondaryOutput = append(secondaryOutput, "Change into your project with "+style.CommandText(fmt.Sprintf("cd %s%s", appPath, string(filepath.Separator))))
		}
		secondaryOutput = append(secondaryOutput, "Start developing and see changes in real-time with "+style.Commandf("run", true))

		clients.IO.PrintInfo(ctx, false, "%s", style.Sectionf(style.TextSection{
			Emoji:     "clipboard",
			Text:      "Next Steps",
			Secondary: secondaryOutput,
		}))
	}
	clients.IO.PrintTrace(ctx, slacktrace.CreateSuccess)
}

// generateRandomAppName will create a random app name based on two words and a number
func generateRandomAppName() string {
	rand.New(rand.NewSource(time.Now().UnixNano()))
	var firstRandomNum = rand.Intn(len(create.Adjectives))
	var secondRandomNum = rand.Intn(len(create.Animals))
	var randomName = fmt.Sprintf("%s-%s-%d", create.Adjectives[firstRandomNum], create.Animals[secondRandomNum], rand.Intn(1000))
	return randomName
}
