---
"slack-cli": patch
---

The `slack app link` and `slack create --app` commands now use the `--token` flag to find the app's team, instead of prompting to select a team from saved logins, so linking works in CI without a login. Passing a `--team` that doesn't match the token's team now errors.
