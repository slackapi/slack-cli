---
"slack-cli": patch
---

Fixed `slack create` to show a clear "Couldn't access app directory" error when the parent folder of the new app does not exist, is a file, or can't be read.
