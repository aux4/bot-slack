#### Description

Provide bot credentials, chatId, formatted text and optional threadId. The adapter returns ok and the Slack message timestamp on success.

#### Usage

```sh
echo '{"chatId":"@everyone"}' | aux4 bot slack send
```

Pass inline files with name and content to upload them together with the reply. The original threadId applies to the whole upload.
