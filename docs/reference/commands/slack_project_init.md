# `slack project init`

Initialize a project to work with the Slack CLI

## Description

Initializes a project to support the Slack CLI.

Adds a .slack directory with the following files:
- project-name/.slack
- project-name/.slack/.gitignore
- project-name/.slack/config.json
- project-name/.slack/hooks.json

Adds the Slack CLI hooks dependency to your project:
- Deno:    Unsupported
- Node.js: Updates package.json
- Python:  Updates requirements.txt or pyproject.toml

Installs your project dependencies when supported:
- Deno:    Supported
- Node.js: npm, pnpm, Yarn or Bun
- Python:  Supported

For Node.js, the CLI checks packageManager in package.json, then the project
lockfile, then pnpm-workspace.yaml. With no match it uses npm. Set
packageManager to resolve conflicting lockfiles. The default Slack hooks
still require npx and a node_modules installation.

Adds an existing app to your project (optional):
- Prompts to add an existing app from app settings
- Runs the command `slack app link`

```
slack project init [flags]
```

## Flags

```
  -E, --environment string   environment to save existing app (local, deployed)
  -h, --help                 help for init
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
$ slack init  # Initialize a project
```

## See also

* [slack project](/tools/slack-cli/reference/commands/slack_project/)	 - Create, manage, and doctor a project

