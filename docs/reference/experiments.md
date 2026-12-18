# Experiments

The Slack CLI has an experiment (`-e`) flag behind which we put features currently under development. These features may be fleeting, may not be perfectly polished, and many will not work without a development instance, but we've made them available for use "at your own risk."

## Available experiments

The following is a list of currently available experiments. We'll remove experiments from this page if we decide they are no longer needed or once they are released, in which case we'll make an announcement about the feature's general availability in the [developer changelog](https://docs.slack.dev/changelog).

- `auto-update`: updates a Slack CLI from the installation scripts in the background after a command in an interactive terminal, and the next command shows the new version. `slack upgrade` installs Slack CLI updates without asking first, including in non-interactive environments.
- `lipgloss`: shows pretty styles.

## Experiments changelog

Below is a list of updates related to experiments.

- **December 2026**: Concluded the `feedback-message` experiment. The [`slack feedback`](/tools/slack-cli/reference/commands/slack_feedback/) command sends a message to the Slack Platform team with the `--message`, `--type`, and `--field` flags, or from the "Send feedback through the Slack CLI" option.
- **December 2026**: Added the `auto-update` experiment for updating the Slack CLI in the background after commands, and for installing Slack CLI updates from the `slack upgrade` command without asking first.
- **December 2026**: Added the `feedback-message` experiment for sending a message to the Slack Platform team with the `slack feedback` command.
- **December 2026**: Concluded the `sandbox-signup` experiment. The [`slack sandbox signup`](/tools/slack-cli/reference/commands/slack_sandbox_signup/) command joins the Slack Developer Program from the Slack CLI, and [`slack sandbox create`](/tools/slack-cli/reference/commands/slack_sandbox_create/) now logs you in to the new sandbox.
- **November 2026**: Added the `sandbox-signup` experiment for signing up to the Slack Developer Program from the Slack CLI.
- **September 2026**: Concluded the `manifest-sync` experiment with full support for two-way manifest sync now enabled by default in the Slack CLI.
- **August 2026**: Concluded the `set-icon` experiment; The Slack CLI now offers full support for icon upload on all app types by default.
- **July 2026**: Added the `manifest-sync` experiment to resolve changed app manifest values between a project and app settings.
- **April 2026**: Concluded the `sandboxes` experiment with full support in the Slack CLI. Refer to the [`slack sandbox create`](/tools/slack-cli/reference/commands/slack_sandbox_create/), [`slack sandbox delete`](/tools/slack-cli/reference/commands/slack_sandbox_delete/), and [`slack sandbox list`](/tools/slack-cli/reference/commands/slack_sandbox_list/) commands for more details.
- **April 2026**: Added the `set-icon` experiment to enable icon upload for non-hosted apps.
- **April 2026**: Concluded the `huh` experiment with full support now enabled by default in the Slack CLI.
- **March 2026**: Split the `charm` experiment into more beautiful `huh` prompts and prettier `lipgloss` styles for ongoing change.
- **March 2026**: Concluded the `bolt` and `bolt-install` experiments with full Bolt framework support now enabled by default in the Slack CLI. All Bolt project features including remote manifest management are now standard functionality. See the announcement [here](https://slack.dev/slackcli-supports-bolt-apps/).
- **February 2026**: Added the `charm` experiment.
- **December 2025**: Concluded the `read-only-collaborators` experiment with full support introduced to the Slack CLI. See the changelog announcement [here](https://docs.slack.dev/changelog/2025/12/04/slack-cli).
- **June 2025**:
  - Updated the `slack run` command to create and install new and existing Bolt framework projects configured with app settings as the source of truth (remote manifest).
  - Added support for creating, installing, and running Bolt projects that manage their app manifest on app settings (remote manifest). New Bolt projects are now configured to have apps managed by app settings rather than by project. When running a project for local development, the app and bot tokens are automatically set, and no longer require developers to export them as environment variables. Existing Bolt projects will continue to work with a project (local) manifest, and linking an app from app settings will configure the project to be managed by app settings (remote manifest). In an upcoming release, support for installing and deploying apps managed by app settings will be implemented.
- **May 2025**: Added the experiment `bolt-install` to enable creating, installing, and running Bolt projects that manage their app manifest on app settings (remote manifest).
- **February 2025**: Added full Bolt framework support to the Slack CLI and removed the features from behind the experiment flag. See the changelog announcement [here](https://docs.slack.dev/changelog/2025/02/27/slack-cli-release).
- **August 2024**: Added the `bolt` experiment for the `slack create` command.
- **January 2024**: Added the experiment `read-only-collaborators`.

## Feedback

We love feedback from our community, so we encourage you to explore and interact with the [GitHub repo](https://github.com/slackapi/slack-cli). Contributions, bug reports, and any feedback are all helpful; let us nurture the Slack CLI together to help make building Slack apps more pleasant for everyone.
