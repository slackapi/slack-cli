---
"slack-cli": minor
---

The `slack init` command no longer asks "Do you want to add an existing app?". Pass `--app` with an app ID, or `--environment`, to link an existing app while initializing, and add `--team` and `--environment` to skip the remaining prompts: `slack init --app A0123456789 --team T0123456789 --environment local`. If the app can't be linked, the command exits with the error and suggests the `slack app link` command, since the project is already initialized. Without either flag, the next steps point to the `slack app link` command.
