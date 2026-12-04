---
"slack-cli": patch
---

`slack manifest sync` and other commands that update an app manifest no longer drop `oauth_config.pkce_enabled`. Apps with PKCE enabled can now be updated from the CLI.
