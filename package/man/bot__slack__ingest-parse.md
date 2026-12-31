#### Description

Call after verification. Supply rawBody and bot. A Slack event ID becomes the deduplication key. Filtered events produce an empty array.

#### Usage

```sh
echo '{"rawBody":"{\"type\":\"event_callback\",\"team_id\":\"T1\",\"api_app_id\":\"A1\",\"event_id\":\"Ev1\",\"event\":{\"type\":\"message\",\"channel_type\":\"im\",\"user\":\"U1\",\"channel\":\"D1\",\"text\":\"hi\"}}"}' | aux4 bot slack ingest-parse
```
