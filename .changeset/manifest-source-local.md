---
"slack-cli": patch
---

The `--manifest-source=local` flag now pushes the project manifest to app settings for `slack run`, `slack deploy` and `slack app install` when the project's `manifest.source` is `remote`. Before, these commands said the app manifest was updated but sent the manifest from app settings back, so changes to `manifest.json` never reached the app. The flag now takes precedence over the saved project source in both directions, so `--manifest-source=remote` keeps app settings on a project saved as `local`.
