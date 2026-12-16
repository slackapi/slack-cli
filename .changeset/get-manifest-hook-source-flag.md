---
"slack-cli": patch
---

When a `get-manifest` hook in `.slack/hooks.json` fails on the `--source` flag the CLI appends to it, as `cat manifest.json` does, the error now suggests removing the hook to read `manifest.json` from the project root, or ending the hook command with `#` to ignore the flag.
