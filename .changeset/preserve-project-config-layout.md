---
"slack-cli": patch
---

`slack create` now keeps the key order and trailing newline of an existing `.slack/config.json` when it writes a new `project_id`.
