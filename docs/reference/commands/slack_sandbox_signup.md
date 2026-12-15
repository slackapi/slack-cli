# `slack sandbox signup`

Sign up for the Slack Developer Program

## Description

Sign up for the Slack Developer Program!

The Developer Program gives you access to sandbox environments for building
and testing Slack apps isolated from your production workspace.

Learn more at [https://api.slack.com/developer-program](https://api.slack.com/developer-program)

```
slack sandbox signup [flags]
```

## Flags

```
      --accept-terms string[="may2024"]   Agree to the terms and acknowledge the privacy policies:
                                            https://slack.com/terms-of-service/slack-developer-program
                                            https://slack.com/terms-of-service/api
                                            https://slack.com/trust/privacy/privacy-policy
                                            https://www.salesforce.com/company/legal/privacy/
                                          
      --country string                    Your country (ISO 3166-1 alpha-2 format, e.g. US)
      --first-name string                 Your first name
  -h, --help                              help for signup
      --last-name string                  Your last name
      --newsletter                        Subscribe to the developer newsletter
      --postal-code string                Your postal code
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
# Sign up for the Developer Program
$ slack sandbox signup

# Sign up, authenticated as your user on the given team with the provided details
$ slack sandbox signup --team T0123456 --postal-code 90210 --country US --newsletter
```

## See also

* [slack sandbox](/tools/slack-cli/reference/commands/slack_sandbox/)	 - Manage developer sandboxes

