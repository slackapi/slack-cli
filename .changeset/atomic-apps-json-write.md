---
"slack-cli": patch
---

Saving the project's `.slack/apps.json` and `.slack/apps.dev.json` files no longer leaves them empty for a moment, so a command stopped partway through keeps its saved apps.
