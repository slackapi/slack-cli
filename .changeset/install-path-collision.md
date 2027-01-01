---
"slack-cli": patch
---

The macOS and Linux install script now installs the Slack CLI when an unrelated `slack` command is elsewhere on `PATH`, and prints a warning instead of aborting. The installer still stops if that unrelated command is at the path it would write.
