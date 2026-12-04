---
"slack-cli": patch
---

The Slack CLI now offers to update itself only when it was installed with the installation scripts. Other installs, such as from Homebrew, nix, or a manual install to a custom path, show the update notice without the prompt.
