---
"slack-cli": patch
---

Fixed a crash when installing an app whose manifest has `oauth_config` with `redirect_urls` but no `scopes`.
