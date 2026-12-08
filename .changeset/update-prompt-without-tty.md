---
"slack-cli": patch
---

Commands run without an interactive terminal, such as by a coding agent, no longer exit with a `prompt_error` when an update check finds a new version. The update notice still prints, without the auto-update prompt.
