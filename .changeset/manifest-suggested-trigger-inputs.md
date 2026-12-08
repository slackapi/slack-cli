---
"slack-cli": patch
---

Commands that read the app manifest now accept `workflows` suggested trigger inputs written as objects, like `{ "value": "..." }`, instead of failing to parse the manifest.
