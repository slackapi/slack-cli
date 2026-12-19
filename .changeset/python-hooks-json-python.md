---
"slack-cli": patch
---

The `slack create` and `slack init` commands now add `python -m slack_cli_hooks.hooks.get_hooks` as the `get-hooks` hook of a new Python project's `.slack/hooks.json`, instead of `python3`, so the hook runs on Windows, where virtual environments don't include `python3`. Projects that already have a `.slack/hooks.json` keep their hooks.
