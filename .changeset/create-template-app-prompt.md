---
"slack-cli": minor
---

The `create` command now prompts you to pick an app when the `--template` holds several apps in subdirectories, such as `slack-samples/bolt-js-starter-agent`. Before, it created a project from the template root, which is not a valid Slack app.
