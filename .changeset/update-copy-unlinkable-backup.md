---
"slack-cli": patch
---

Updating the CLI keeps a working `slack` binary in place when the current binary can't be hard linked into the backup, and restores the previous version when placing the update fails on Windows.
