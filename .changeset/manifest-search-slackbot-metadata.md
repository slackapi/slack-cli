---
"slack-cli": patch
---

Commands that create, update or validate an app from its project manifest no longer drop `features.search.slackbot_metadata`, and no longer send `features.search.enable_ai_answers`, which the app manifest reference doesn't include.
