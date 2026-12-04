---
"slack-cli": minor
---

`slack sandbox delete` now also removes the saved login for the deleted sandbox and, when run from a project's root directory, any apps for it in the project's `.slack/apps.json` and `.slack/apps.dev.json`, so commands no longer offer a sandbox that doesn't exist.
