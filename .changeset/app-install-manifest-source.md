---
"slack-cli": minor
---

The `slack app install` command now takes the `--manifest-source` flag that `slack run` and `slack deploy` already have, so manifest differences can be resolved without a prompt: `local` pushes the project manifest to app settings and `remote` keeps app settings.
