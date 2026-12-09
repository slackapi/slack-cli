---
"slack-cli": patch
---

Commands stopped with Ctrl+C or a `SIGTERM`, such as `slack activity --tail`, no longer risk removing the deployed apps saved in the project's `.slack/apps.json` file.
