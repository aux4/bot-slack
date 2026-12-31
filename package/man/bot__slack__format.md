#### Description

Pass markdown to get Slack mrkdwn in text. The formatter escapes literal Slack tags and preserves code.

#### Usage

```sh
echo '{"markdown":"**hi** & <test>"}' | aux4 bot slack format
```
