---
"slack-cli": minor
---

The `slack feedback` command can now send your feedback straight to the Slack Platform team. Write a message with `--message`, add a `--type` of `comment`, `issue`, `idea`, or `praise`, and add details with `--field key=value`, like `slack feedback --message "The deploy error didn't say which manifest field was wrong" --type issue --field command=deploy`. Or run `slack feedback` and choose "Send feedback through the Slack CLI". You can send up to 20 messages a day. The `--name` and `--no-prompt` flags are deprecated: use `--force` to skip prompts.
