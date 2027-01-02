---
"slack-cli": patch
---

The `manifest` and `manifest info` commands now explain that the `manifest.json` file in the project root is used when no `get-manifest` hook is defined. A missing `manifest.json` file now suggests how to fix it.
