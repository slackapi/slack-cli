---
"slack-cli": patch
---

`slack api` now exits with an error (exit code 1) when the Slack API response is JSON with `"ok": false`, and shows Slack's `error` code with the CLI's usual message and suggestion for it. The response body is still printed to stdout. Scripts that relied on `slack api` exiting 0 for a failed call will now see a non-zero exit code.
