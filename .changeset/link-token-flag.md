---
"slack-cli": patch
---

The `slack app link`, `slack create --app` and `slack init --app` commands now use the `--token` flag to find the app's team, instead of prompting to select a team from saved logins, so linking works in CI without a login, and `slack create --app` updates `manifest.json` from app settings with that token. Passing a `--team` that doesn't match the token's team now errors.
