---
"slack-cli": patch
---

The `slack create` command now accepts the `--environment` flag in any case, like `slack app link`, and rejects `deploy` before creating the project, since only `local` and `deployed` can link an app.
