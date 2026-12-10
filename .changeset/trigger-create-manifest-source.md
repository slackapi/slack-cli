---
"slack-cli": minor
---

The `slack trigger create` command now takes the `--manifest-source` flag that `slack app install`, `slack run` and `slack deploy` already have, so manifest differences found while it installs the app can be resolved without a prompt.
