---
"slack-cli": patch
---

`slack run` now reinstalls the app after manifest changes, and removes it on exit with `--cleanup`, after the login token expires, instead of failing with a `token_expired` error.
