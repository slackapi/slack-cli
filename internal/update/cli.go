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

package update

import (
	"context"
	"fmt"

	"github.com/slackapi/slack-cli/internal/cmdutil"
	"github.com/slackapi/slack-cli/internal/experiment"
	"github.com/slackapi/slack-cli/internal/iostreams"
	"github.com/slackapi/slack-cli/internal/shared"
	"github.com/slackapi/slack-cli/internal/slackerror"
	"github.com/slackapi/slack-cli/internal/style"
	"github.com/spf13/cobra"
	"golang.org/x/mod/semver"
)

var MetadataURL = "https://docs.slack.dev/tools/metadata.json"

const changelogURL = "https://docs.slack.dev/changelog"

// startBackgroundUpdateFunc starts the detached process that installs an update, and is replaced in tests
var startBackgroundUpdateFunc = startBackgroundUpdate

// CLIDependency contains information about the
// current version and the latest CLI release version
// from Slack CLI metadata
type CLIDependency struct {
	clients     *shared.ClientFactory
	version     string
	releaseInfo *LatestCLIRelease
}

// NewCLIDependency creates and returns a new instance of CLIDependency
func NewCLIDependency(clients *shared.ClientFactory, version string) *CLIDependency {
	cliDependency := &CLIDependency{
		clients: clients,
		version: version,
	}
	return cliDependency
}

// CheckForUpdate retrieves and sets the LatestCLIRelease that describes
// the latest update available directly to the CLIDependency instance
// Synchronous version of CheckForUpdateInBackground
func (c *CLIDependency) CheckForUpdate(ctx context.Context) error {
	httpClient, err := newHTTPClient()
	if err != nil {
		return err
	}

	metadata := Metadata{httpClient: httpClient}
	c.releaseInfo, err = metadata.CheckForUpdate(ctx, MetadataURL, c.version)
	if err != nil {
		return slackerror.New(slackerror.ErrCLIUpdateCheck).WithRootCause(err)
	}

	return nil
}

func (c *CLIDependency) HasUpdate() (bool, error) {
	return c.releaseInfo != nil, nil
}

// PrintUpdateNotification notifies the user that a new version is available and provides upgrade instructions for Homebrew. Returns a bool representing whether the user wants the self-update to run
// With the auto-update experiment, an eligible Slack CLI starts updating in the background instead of printing the notice, and others print the notice without a prompt
func (c *CLIDependency) PrintUpdateNotification(cmd *cobra.Command) (bool, error) {
	ctx := cmd.Context()

	if c.clients.Config.WithExperimentOn(experiment.AutoUpdate) {
		if c.shouldAutoUpdate(ctx) {
			err := startBackgroundUpdateFunc(ctx, c.clients, c.releaseInfo.Version)
			if err == nil {
				return false, nil
			}
			c.clients.IO.PrintDebug(ctx, "Failed to start the background update: %s", err)
		}
		c.printNotice(cmd)
		return false, nil
	}

	c.printNotice(cmd)
	if IsHomebrew(cmdutil.GetProcessName()) || !isInstallScript(ctx, c.clients) || !c.clients.IO.IsTTY() {
		return false, nil
	}
	selfUpdatePrompt := fmt.Sprintf("%sDo you want to auto-update to the latest version now?", style.Emoji("rocket"))
	return c.clients.IO.ConfirmPrompt(ctx, selfUpdatePrompt, iostreams.ConfirmPromptConfig{
		Default: false,
	})
}

// printNotice prints that a new version is available, with the release notes and how to update
// a Slack CLI from Homebrew or from the download page
func (c *CLIDependency) printNotice(cmd *cobra.Command) {
	processName := cmdutil.GetProcessName()

	cmd.Printf(
		"\n%s\n   %s → %s\n\n%s\n   %s\n",
		style.Bold(fmt.Sprintf("%sA new version of the Slack CLI is available:", style.Emoji("seedling"))),
		style.Secondary(c.version),
		style.CommandText(c.releaseInfo.Version),
		"   You can read the release notes at:",
		style.CommandText(changelogURL),
	)

	if IsHomebrew(processName) {
		cmd.Printf(
			"\n   To update with Homebrew, run: %s\n\n",
			style.CommandText(fmt.Sprintf("brew update && brew upgrade %s", processName)),
		)
	} else {
		cmd.Printf(
			"\n   To manually update, visit the download page:\n   %s\n\n",
			style.CommandText("https://docs.slack.dev/tools/slack-cli"),
		)
	}
}

// shouldAutoUpdate returns true when the auto-update experiment is on and the Slack CLI can
// update in the background: a release build from the installation scripts that stays on the
// same major version, outside of CI, with an interactive terminal to report the result on
func (c *CLIDependency) shouldAutoUpdate(ctx context.Context) bool {
	currentVersion := ensureVPrefix(c.version)
	latestVersion := ensureVPrefix(c.releaseInfo.Version)
	return c.clients.Config.WithExperimentOn(experiment.AutoUpdate) &&
		semver.Prerelease(currentVersion) == "" &&
		semver.Major(currentVersion) == semver.Major(latestVersion) &&
		!isCI() &&
		c.clients.IO.IsTTY() &&
		isInstallScript(ctx, c.clients)
}
