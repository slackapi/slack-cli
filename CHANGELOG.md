# slack-cli

## 4.17.0

### Minor Changes

- 1642699: The `slack feedback` command can now send your feedback straight to the Slack Platform team. Write a message with `--message`, add a `--type` of `comment`, `issue`, `idea`, or `praise`, and add details with `--field key=value`, like `slack feedback --message "The deploy error didn't say which manifest field was wrong" --type issue --field command=deploy`. Or run `slack feedback` and choose "Send feedback through the Slack CLI". You can send up to 20 messages a day. The `--name` and `--no-prompt` flags are deprecated: use `--force` to skip prompts.
- 98bef75: The `slack init` command no longer asks "Do you want to add an existing app?". Pass `--app` with an app ID, or `--environment`, to link an existing app while initializing, and add `--team` and `--environment` to skip the remaining prompts: `slack init --app A0123456789 --team T0123456789 --environment local`. If the app can't be linked, the command exits with the error and suggests the `slack app link` command, since the project is already initialized. Without either flag, the next steps point to the `slack app link` command.

### Patch Changes

- 5b71a35: The `slack create` command now accepts the `--environment` flag in any case, like `slack app link`, and rejects `deploy` before creating the project, since only `local` and `deployed` can link an app.
- a52b027: `slack create --subdir /` now creates the project from the root of the template on Windows, like it does on macOS and Linux, instead of returning an error that the path must be relative.
- 6fb63c2: The `slack app link`, `slack create --app` and `slack init --app` commands now use the `--token` flag to find the app's team, instead of prompting to select a team from saved logins, so linking works in CI without a login, and `slack create --app` updates `manifest.json` from app settings with that token. Passing a `--team` that doesn't match the token's team now errors.
- 19a601b: The `slack create` and `slack init` commands now add `python -m slack_cli_hooks.hooks.get_hooks` as the `get-hooks` hook of a new Python project's `.slack/hooks.json`, instead of `python3`, so the hook runs on Windows, where virtual environments don't include `python3`. Projects that already have a `.slack/hooks.json` keep their hooks.
- c135a20: The `slack run` command now exits successfully when the connection to Slack closes cleanly, instead of exiting with a `local_app_run_clean_exit` error.

## 4.16.0

### Minor Changes

- dcf4e42: The `slack create` command now creates the project in the current directory when it's given the path of that directory, like `slack create "$(pwd)"`, and the directory is empty, instead of creating another directory beside it.
- dfe84b2: The `slack delete` command now suggests running `slack uninstall` first when an app can't be deleted because it's still installed.
- e6e408b: The `slack trigger create` command now takes the `--manifest-source` flag that `slack app install`, `slack run` and `slack deploy` already have, so manifest differences found while it installs the app can be resolved without a prompt.

### Patch Changes

- 53cd441: `slack run` and `slack activity --tail` now keep showing activity logs after the login token expires, instead of exiting with a `token_expired` error.
- 5e2ec73: Saving the project's `.slack/apps.json` and `.slack/apps.dev.json` files no longer leaves them empty for a moment, so a command stopped partway through keeps its saved apps.
- 3ecccc9: Commands stopped with Ctrl+C or a `SIGTERM`, such as `slack activity --tail`, no longer risk removing the deployed apps saved in the project's `.slack/apps.json` file.
- 9bce6e5: The `slack feedback` command now skips prompts with the `--force` flag and prints every feedback option, and the feedback options have clearer names.
- 7d29bde: `slack feedback` and the `failed_datastore_operation`, `feedback_not_sent`, `internal_error`, and `invalid_s3_key` errors now point to the Slack help form at https://slack.com/help/requests/new, instead of the retired feedback@slack.com address.
- a3ce2f6: Errors from the `team.info`, `conversations.info`, and `users.info` Slack API methods now name the method that returned them.
- 21ac192: Fixed a crash when installing an app whose manifest has `oauth_config` with `redirect_urls` but no `scopes`.
- e55ef8e: Commands that create, update or validate an app from its project manifest no longer drop `features.assistant_view.actions` or `features.code_channels.suppress_mention_ephemeral`.
- f128a15: Commands that create, update or validate an app from its project manifest no longer drop `oauth_config.is_enterprise_managed_auth_supported`.
- 4b89b7d: Commands that create, update or validate an app from its project manifest no longer drop the `description` or `icon_emoji` of each `mcp_servers` entry.
- 1523f6f: Commands that create, update or validate an app from its project manifest no longer drop `features.search.slackbot_metadata`, and no longer send `features.search.enable_ai_answers`, which the app manifest reference doesn't include.
- 393ac4c: Commands that read the app manifest now accept `workflows` suggested trigger inputs written as objects, like `{ "value": "..." }`, instead of failing to parse the manifest.
- 8d3a28a: `slack run` now reinstalls the app after manifest changes, and removes it on exit with `--cleanup`, after the login token expires, instead of failing with a `token_expired` error.
- 602413d: The `slack trigger access` command now suggests the `--include-app-collaborators` flag when it can't ask whether to include app collaborators in a non-interactive terminal.
- 8fac488: Fixed `slack trigger list` repeating the triggers from earlier pages each time you choose to show more triggers.
- be1a18f: An interrupted update from `slack upgrade` or the update prompt, such as one stopped by a `SIGTERM` or a shutdown, no longer leaves the CLI missing on macOS and Linux.
- 8c57690: Updating the CLI keeps a working `slack` binary in place when the current binary can't be hard linked into the backup, and restores the previous version when placing the update fails on Windows.
- a0547d4: Commands run without an interactive terminal, such as by a coding agent, no longer exit with a `prompt_error` when an update check finds a new version. The update notice still prints, without the auto-update prompt.
- 9c251e8: An update from `slack upgrade` or the update prompt that fails and then can't restore the previous version now shows why the restore failed, alongside why the update failed.
- 502d222: The CLI no longer hangs at startup on Windows when it runs without a console window and with redirected input or output.

## 4.15.0

### Minor Changes

- 6181a79: The `slack app install` command now takes the `--manifest-source` flag that `slack run` and `slack deploy` already have, so manifest differences can be resolved without a prompt: `local` pushes the project manifest to app settings and `remote` keeps app settings.
- 48c294a: The `slack create .` command now creates a project in the current directory when it's empty, and keeps the app names from the template unless the `--name` flag is provided.
- fc73271: The `create` command now prompts you to pick an app when the `--template` holds several apps in subdirectories, such as `slack-samples/bolt-js-starter-agent`. Before, it created a project from the template root, which is not a valid Slack app.
- b4b5b02: `slack sandbox delete` now also removes the saved login for the deleted sandbox and, when run from a project's root directory, any apps for it in the project's `.slack/apps.json` and `.slack/apps.dev.json`, so commands no longer offer a sandbox that doesn't exist.
- 7db00e5: The `slack sandbox signup` command is now available without the `sandbox-signup` experiment, so authenticated developers can join the Slack Developer Program from the Slack CLI. `slack sandbox create` now also logs you in to the new sandbox, so you can start developing with `slack run` right away.

### Patch Changes

- ae3686b: `slack api --app` now errors when it can't get a bot token for the app, instead of sending the request without a token. A deployed app that runs on Slack gets a clear error, since its bot token stays on Slack.
- 8ef35f8: `slack api --app` now errors when it's run outside a project, instead of ignoring the flag and sending the request with another token or none.
- 7dd4824: `slack api` now exits with an error (exit code 1) when the Slack API response is JSON with `"ok": false`, and shows Slack's `error` code with the CLI's usual message and suggestion for it. The response body is still printed to stdout. Scripts that relied on `slack api` exiting 0 for a failed call will now see a non-zero exit code.
- 47a3760: Fixed `slack create` to show a clear "Couldn't access app directory" error when the parent folder of the new app does not exist, is a file, or can't be read.
- f57f561: The `function access` command now says "user" or "users" to match the number of users granted or revoked from the prompts.
- 30d2975: When a command that asks for a secret, such as `slack env set`, runs without an interactive terminal, the error now suggests running it in a terminal to enter the value with hidden input, before mentioning the flag.
- ec4ff9f: `slack manifest sync` and other commands that update an app manifest no longer drop `oauth_config.pkce_enabled`. Apps with PKCE enabled can now be updated from the CLI.
- 57a0941: The `--manifest-source=local` flag now pushes the project manifest to app settings for `slack run`, `slack deploy` and `slack app install` when the project's `manifest.source` is `remote`. Before, these commands said the app manifest was updated but sent the manifest from app settings back, so changes to `manifest.json` never reached the app. The flag now takes precedence over the saved project source in both directions, so `--manifest-source=remote` keeps app settings on a project saved as `local`.
- 342cd52: The `sandbox create` command no longer writes the `--password` value to the debug log file or to traces.
- 64d597a: The Slack CLI now offers to update itself only when it was installed with the installation scripts. Other installs, such as from Homebrew, nix, or a manual install to a custom path, show the update notice without the prompt.
- ef90f9a: `SLACK_DISABLE_TELEMETRY` now also stops the CLI from sending traces.
- 6b24134: The Slack CLI now checks for updates again after about an hour when a check fails, such as while offline, instead of waiting a full day.
- 249a48f: The `slack upgrade` command now shows an error when it can't check for updates, such as while offline, instead of reporting that the latest version is installed.
