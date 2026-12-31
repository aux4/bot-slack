# Slack channel adapter

## Reject unsigned requests

```execute
echo '{"method":"POST","rawBody":"{}"}' | aux4 bot slack verify
```

```expect:json
{
  "statusCode": 401,
  "valid": false
}
```

## Normalize a verified DM

```execute
echo '{"rawBody":"{\"type\":\"event_callback\",\"team_id\":\"T1\",\"api_app_id\":\"A1\",\"event_id\":\"Ev1\",\"event\":{\"type\":\"message\",\"channel_type\":\"im\",\"user\":\"U1\",\"channel\":\"D1\",\"text\":\"hi\"}}"}' | aux4 bot slack ingest-parse
```

```expect:json
[
  {
    "chatId": "D1",
    "files": [],
    "key": "Ev1",
    "kind": "message",
    "text": "hi",
    "userId": "U1"
  }
]
```

## Acknowledge typing

```execute
echo '{}' | aux4 bot slack typing
```

```expect:json
{
  "ok": true
}
```

## Render Markdown

```execute
echo '{"markdown":"**hi** & <test>"}' | aux4 bot slack format
```

```expect:json
{
  "text": "*hi* &amp; &lt;test&gt;"
}
```

## Reject invalid file IDs

```execute
echo '{"file":{"id":"../bad"}}' | aux4 bot slack download
```

```error:partial
Slack file ID and temporary directory required
```

## Reject invalid destinations

```execute
echo '{"chatId":"@everyone"}' | aux4 bot slack send
```

```error:partial
invalid or disallowed Slack destination
```
