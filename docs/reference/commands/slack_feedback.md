# `slack feedback`

Share feedback about your experience or project

## Description

Help us make the Slack Platform better with your feedback.

Send a message to the Slack Platform team from the command line with the
--message flag. Sending a message requires a login and can include a --type
and extra details with --field flags. Messages are read by the Slack team but
don't receive replies.

Without a message, choose a feedback option to open in the browser for help,
questions, or to report issues on GitHub.

```
slack feedback [flags]
```

## Flags

```
      --field stringArray   add a "key=value" detail to the message (up to 20)
  -h, --help                help for feedback
      --message string      send a feedback message of up to 10000 characters
      --type string         type of the message: issue, idea, praise, comment (default "comment")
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
# Send a feedback message
$ slack feedback --message "Deploys are fast!" --type praise

# Send a feedback message with extra details
$ slack feedback --message "Run is slow" --type issue --field command=run

# Choose a feedback option to open in the browser
$ slack feedback
```

## See also

* [slack](/tools/slack-cli/reference/commands/slack/)	 - Slack command-line tool

