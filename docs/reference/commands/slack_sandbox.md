# `slack sandbox`

Manage developer sandboxes

## Description

Manage Slack developer sandboxes without leaving your terminal.
Use the --team flag to select the authentication to use for these commands.

Prefer a UI? Head over to
[https://api.slack.com/developer-program/sandboxes](https://api.slack.com/developer-program/sandboxes)

New to the Developer Program? Sign up at
[https://api.slack.com/developer-program/join](https://api.slack.com/developer-program/join)

```
slack sandbox <subcommand> [flags]
```

## Flags

```
  -h, --help   help for sandbox
```

## Global flags

```
      --accessible           use accessible prompts for screen readers
  -a, --app string           use a specific app ID or environment
      --config-dir string    use a custom path for system config directory
  -e, --experiment strings   use the experiment(s) in the command
  -f, --force                ignore warnings and continue executing command
      --no-color             remove styles and formatting from outputs
  -s, --skip-update          skip checking for latest version of CLI
  -w, --team string          select workspace or organization by team name or ID
      --token string         set the access token associated with a team
                               (use - to read from standard input)
  -v, --verbose              print debug logging and additional info
```

## See also

* [slack](/tools/slack-cli/reference/commands/slack/)	 - Slack command-line tool
* [slack sandbox create](/tools/slack-cli/reference/commands/slack_sandbox_create/)	 - Create a developer sandbox
* [slack sandbox delete](/tools/slack-cli/reference/commands/slack_sandbox_delete/)	 - Delete a developer sandbox
* [slack sandbox list](/tools/slack-cli/reference/commands/slack_sandbox_list/)	 - List developer sandboxes
* [slack sandbox signup](/tools/slack-cli/reference/commands/slack_sandbox_signup/)	 - Sign up for the Slack Developer Program

