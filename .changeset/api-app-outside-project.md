---
"slack-cli": patch
---

`slack api --app` now errors when it's run outside a project, instead of ignoring the flag and sending the request with another token or none.
