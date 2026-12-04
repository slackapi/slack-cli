---
"slack-cli": patch
---

When a command that asks for a secret, such as `slack env set`, runs without an interactive terminal, the error now suggests running it in a terminal to enter the value with hidden input, before mentioning the flag.
