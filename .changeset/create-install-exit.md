---
"slack-cli": patch
---

`slack create` now exits with a nonzero status when dependency installation fails. The project files are preserved so you can install the dependencies manually.
