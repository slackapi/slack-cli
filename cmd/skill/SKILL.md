---
name: slack-cli
description: "Use when a developer works with the Slack CLI (slack command) to create, run, or manage a Slack app from the terminal: logging in or authenticating (slack login), adding a team or switching workspaces, running locally (slack run), including starting an existing app to try a code change, deploying, editing the app manifest, calling Web API methods (slack api), or searching Slack docs (slack docs search)."
---

# Slack CLI

Use the Slack CLI to create, run, and manage Slack apps — including calling Web API methods directly and searching Slack developer documentation from the terminal.

For initial setup (sandbox creation, project scaffolding from templates), use the `create-slack-app` skill instead.

---

## Step 1: Detect the Slack CLI

Resolve the path to the **public** Slack CLI before running any other command. We refer to the resolved value as `SLACK_CMD` — substitute it everywhere below. **Try 1a → 1b → 1c in order; do not skip ahead.**

### 1a. Standard install path (preferred — no verification needed)

The official install scripts place the binary at a fixed per-user path. If the file exists, use it directly: only the install script writes to that path.

- macOS / Linux: `~/.slack/bin/slack`
- Windows: `%USERPROFILE%\AppData\Local\slack-cli\bin\slack.exe` (or `%USERPROFILE%\.slack-cli\bin\slack.exe` as a fallback)

POSIX shell:

```bash
[ -x "$HOME/.slack/bin/slack" ] && echo "$HOME/.slack/bin/slack"
```

PowerShell:

```powershell
$p = "$env:USERPROFILE\AppData\Local\slack-cli\bin\slack.exe"
if (Test-Path $p) { $p } elseif (Test-Path "$env:USERPROFILE\.slack-cli\bin\slack.exe") { "$env:USERPROFILE\.slack-cli\bin\slack.exe" }
```

If a path is returned, set `SLACK_CMD` to that **absolute path** and go to **1d**. Do not also run `_fingerprint`.

### 1b. `slack` on PATH (verify with fingerprint)

If 1a found nothing, try `slack` on PATH:

```bash
slack _fingerprint 2>/dev/null
```

If it outputs `d41d8cd98f00b204e9800998ecf8427e`, set `SLACK_CMD=slack` and go to **1d**.

### 1c. Ask about an alias, or install

If 1b fails or returns a different value, ask the developer one question using AskUserQuestion. The options cover both the alias and the install, so the developer chooses whether a remote script runs on their machine:

- "I couldn't find the public Slack CLI on your system. Is it installed under a different name or alias, or should it be installed?"

- Options:
  - "It's aliased as..." (let them provide the alias)
  - "Install it for me" (runs the Slack CLI install script from `downloads.slack-edge.com`)
  - "Show me the command, I'll install it"

- **Aliased:** verify it with `<alias> _fingerprint 2>/dev/null`. If it outputs `d41d8cd98f00b204e9800998ecf8427e`, set `SLACK_CMD=<alias>` and go to **1d**. Otherwise it isn't the public Slack CLI: tell the developer and ask again.

- **Install it for me:** run the install script, then re-run **1a**. The install script writes `~/.slack/bin/slack`.

  ```text
  curl -fsSL https://downloads.slack-edge.com/slack-cli/install.sh | bash
  ```

- **Show me the command:** print the install command above and don't run it. Wait for the developer to say it's installed, then re-run **1a**. If 1a still finds nothing, tell them and ask this question again.

Only run the install script when the developer picks "Install it for me". Any other answer, including one typed in by the developer, is not consent to run it. A typed answer like "I'll install it myself" takes the "Show me the command" path.

### 1d. Continue where you left off

Once `SLACK_CMD` is set, go back to the skill that sent you to this step, if one did. Continue right after the instruction that sent you here, not at that skill's next numbered step, because the rest of its current step may still apply (the `slack-api` skill checks authentication next, in the same step). For example, the `create-slack-app` skill continues at "Verify the CLI version". This matters most after the developer installs the CLI themselves, because the conversation paused there. If no other skill sent you here, go on to Step 2.

**Common mistakes:** Don't use `which slack` to discover the binary — `which` resolves any shell alias and defeats the point of 1a. In Git Bash on Windows, use the POSIX probe form, not PowerShell.

---

## Step 2: Command Discovery via Help

**Always run `SLACK_CMD <command> --help` before constructing a command you have not used in the current session.** Do not guess at flags — the help output is the source of truth.

- `SLACK_CMD help` — lists all available command groups
- `SLACK_CMD <command> --help` — shows subcommands, flags, and usage examples

If a command or flag in this skill is missing from the help output, the installed CLI is older than this skill. Ask the developer to run `SLACK_CMD upgrade`, then check the help output again.

### Resolving `--app` and `--team` values

When a command requires `--app` or `--team`:

- **App ID**: Run `SLACK_CMD app list` from the project directory to see installed apps and their IDs.
- **Team ID**: Run `SLACK_CMD auth list` to see authenticated workspaces and their team IDs.

---

## Step 3: Searching Documentation (`slack docs search`)

Search Slack's developer documentation directly from the terminal.

```bash
SLACK_CMD docs search "<query>" --output=text --limit=5
```

Use `--output=text` for concise terminal-readable results. Use this when you are already running CLI commands and want to:

- Check a Slack feature before implementing it
- Verify API behavior or required scopes
- Look up Block Kit elements, event types, or method parameters

---

## Step 4: Calling Web API Methods (`slack api`)

Call any Slack Web API method directly. Run `SLACK_CMD api --help` for full details and examples.

Parameters are passed as positional `key=value` pairs (NOT `--key=value` flags):

```bash
SLACK_CMD api chat.postMessage channel=C0123456789 text="Hello from the CLI"
```

**Important distinction**: `--team`, `--token`, `--json`, and `--data` are meta-flags (prefixed with `--`). API method parameters use positional `key=value` syntax without dashes.

**Reference**: Full method list at <https://docs.slack.dev/reference/methods.md>.

---

## Step 5: Authentication (`slack auth`)

### When to run this flow

Slack auth is **per-team**, not a single boolean. Run the seamless login flow below whenever any of these is true:

- The developer is not authenticated to any team yet.
- The developer wants to **add a new team / workspace / sandbox**, even if `SLACK_CMD auth list` already shows other teams.
- The developer asks to log in, switch teams, or re-authenticate.

`SLACK_CMD auth list` showing other teams is **not** a reason to skip login — those are different teams. Ask the developer which team they want, then run the flow.

The flow below is the same for every kind of workspace. `/slackauthticket` works in any workspace the developer belongs to, whether that is a developer sandbox, a Free Team, or a production workspace, so there is no sandbox-specific login. Which target to prefer is the `create-slack-app` skill's call (**Step 3: Choose Where to Install the App**).

### Inspect existing auth (optional)

```bash
SLACK_CMD auth list
```

Use this to show the developer which teams are already authenticated, or to confirm a successful login. Do not treat a non-empty list as "auth complete" when the developer asked to log in to a new team.

### Run the seamless login flow

The agent drives this end-to-end — **no separate terminal window, no browser confirmation**.

`SLACK_CMD login --no-prompt` makes the CLI emit a single-use ticket and exit immediately instead of waiting on stdin. Slack itself renders the challenge code **inside a workspace modal** when the developer sends the `/slackauthticket` slash command — there is no browser step. The agent submits the challenge back to the CLI to complete login.

**1. Start login and capture the ticket**

```bash
SLACK_CMD login --no-prompt
```

The CLI prints a `/slackauthticket <ticket>` slash command and exits. Capture the ticket — you will need it in step 4. Sample output:

```text
📋 Run the following slash command from any Slack channel in the workspace
   you'd like to authenticate

   /slackauthticket eyJ0eXAiOiJKV1QiLCJh…

? Slack will then show you a challenge code. Submit it via:
   slack login --ticket <ticket> --challenge <code>
```

**2. Hand the slash command to the developer**

Show the full `/slackauthticket …` line and ask the developer to paste it into the message box of the Slack workspace they want to authenticate, then send it. Slack responds with a modal containing a short challenge code (e.g. `JDt1IK7X`).

**3. Collect the challenge code**

Use `AskUserQuestion` to ask the developer for the challenge code shown in the Slack modal. Wait for their answer — do not guess or default.

**4. Complete login**

```bash
SLACK_CMD login --ticket <ticket> --challenge <code>
```

On success the CLI returns the team name and ID. Verify with `SLACK_CMD auth list` and report the team back to the developer.

**Troubleshooting**: tickets are single-use and time-limited. If step 4 fails with an invalid/expired ticket or wrong challenge, restart from step 1 with a fresh `SLACK_CMD login --no-prompt` — do not retry the same ticket.

Use `--team <team_id>` on individual commands to target a specific workspace without switching globally.

### Red flags — STOP

If you catch yourself thinking any of these, you are about to regress to the old broken flow:

| Rationalization | Reality |
|---|---|
| "`auth list` already shows teams, so login isn't needed." | Auth is per-team. The developer asked for a _new_ team — drive the flow. |
| "`slack login` needs browser confirmation, so I can't drive it." | False with `--no-prompt`. The challenge code appears in Slack's modal, not a browser. The agent runs both `slack login` invocations itself. |
| "I should tell the developer to run `slack login` in a separate terminal." | Never. Step 5 is the agent's job from start to finish. |

**All of these mean: run `SLACK_CMD login --no-prompt` yourself and follow the four numbered steps above.**

---

## Step 6: Running an App Locally (`slack run`)

Run `SLACK_CMD run --help` for all available flags.

### Resolve the app or team target

Run `SLACK_CMD app list` from the project directory to check for installed apps:

- **If an app exists**: Use `--app=<app_id>` in the run command.
- **If no apps are listed**: Use `--team=<team_id>` instead (get the team ID from `SLACK_CMD auth list`).

### Start the dev server in the background

Run this command as a **background process** so the developer can continue working:

**If an app ID was found:**

```bash
cd <project-dir> && SLACK_CMD run --app=<app_id>
```

**If no apps — use the team ID:**

```bash
cd <project-dir> && SLACK_CMD run --team=<team_id>
```

### Ask before granting workspaces on an Enterprise organization

The first time an app is installed to an Enterprise organization, the CLI asks which of the organization's workspaces the app can access. A background process cannot answer, so the CLI stops with `The input device is not a TTY or does not support interactivity` and prints the prompt it would have shown:

```text
› Choose a workspace to grant access:
    All of them
    Acme Sales T0123456789
    Acme Support T0987654321
```

When you see this, **ask the developer the same question, with the choices in the same order**: all of the organization's workspaces first, then each workspace by name. Never choose for the developer. Granting all workspaces makes the app available to everyone in the organization, so it is the developer's decision. Then run the command again with their answer:

- **All of them**: add `--org-workspace-grant=all`
- **One workspace**: add `--org-workspace-grant=<workspace_team_id>`, using the `T` team ID printed next to that workspace

If the CLI stops without listing the workspaces, ask the developer whether to grant all workspaces or just one, and for that workspace's team ID if they pick one.

### Confirm the app is running

Read the background process's output before saying anything to the developer. The workspace question above only shows up there, and the process has already exited when it does. Once the output shows the app has started, tell the developer the app is running in the background. They can ask:

- "What's the status of the dev server?" — to check on it
- "Show me the output from slack run" — to see activity logs
- "Stop the dev server" — to terminate the process

---

## Step 7: Managing the Manifest

Run `SLACK_CMD manifest --help` for subcommands (`validate`, `info`) and the `--source local|remote` flag.

Use `SLACK_CMD manifest validate` before deploying or when something seems wrong with the app configuration.

---

## Step 8: Other Commands

For any other command group (e.g., `trigger`, `datastore`, `env`, `collaborator`, `external-auth`, `deploy`), run `SLACK_CMD <command> --help` to discover subcommands and flags. Run `SLACK_CMD help` to see all available command groups.

---

## Notes

- `SLACK_CMD` is a placeholder — always substitute the actual command name resolved in Step 1.
- **Always run `--help`** before constructing a command you have not used in the current session.
- Interactive commands (e.g., `slack trigger create` without `--trigger-def`) cannot be run in the background. Tell the developer to run these in a **new terminal window**. `slack login` is **not** in this category — drive it inline using the `--no-prompt` / `--ticket` / `--challenge` flow in Step 5.
- `slack run` runs locally for development. `slack deploy` deploys to Slack's hosted infrastructure, unless `.slack/hooks.json` defines a `deploy` hook, in which case it runs that hook instead (see the `deploy-slack-app` skill). These are different operations, so do not confuse them.
