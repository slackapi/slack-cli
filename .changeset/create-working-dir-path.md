---
"slack-cli": minor
---

The `slack create` command now creates the project in the current directory when it's given the path of that directory, like `slack create "$(pwd)"`, and the directory is empty, instead of creating another directory beside it.
