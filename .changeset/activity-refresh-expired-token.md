---
"slack-cli": patch
---

`slack run` and `slack activity --tail` now keep showing activity logs after the login token expires, instead of exiting with a `token_expired` error.
