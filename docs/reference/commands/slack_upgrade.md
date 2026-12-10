# `slack upgrade`

Checks for available updates to the CLI or SDK

## Description

Checks for available updates to the CLI or the SDKs of a project

If there are any, then you will be prompted to upgrade

In non-interactive environments (CI/CD, scripts, piped output),
update checks still run but the auto-update prompt is skipped.
To suppress update checks entirely on other commands, use
--skip-update or set SLACK_SKIP_UPDATE.

With the auto-update experiment, a Slack CLI from the installation
scripts updates without a prompt, in non-interactive environments too.

The changelog can be found at [https://docs.slack.dev/changelog](https://docs.slack.dev/changelog)

```
slack upgrade [flags]
```

## Flags

```
  -h, --help   help for upgrade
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

## Examples

```
$ slack upgrade  # Check for any available updates
```

## See also

* [slack](/tools/slack-cli/reference/commands/slack/)	 - Slack command-line tool

