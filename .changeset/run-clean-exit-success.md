---
"slack-cli": patch
---

The `slack run` command now exits successfully when the connection to Slack closes cleanly, instead of exiting with a `local_app_run_clean_exit` error.
