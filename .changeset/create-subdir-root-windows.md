---
"slack-cli": patch
---

`slack create --subdir /` now creates the project from the root of the template on Windows, like it does on macOS and Linux, instead of returning an error that the path must be relative.
