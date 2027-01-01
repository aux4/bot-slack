# aux4/bot-slack

Connect Slack direct messages and app mentions to an [aux4/bot](https://github.com/aux4/bot) worker. The adapter verifies signed Slack Events requests and uses [community/slack](https://github.com/aux4-community/slack) for replies and file downloads.

## Add a Slack channel

```sh
aux4 aux4 pkger install aux4/bot-slack
```

Merge this example into an existing bot service. Keep the existing queue, database and other channels. Replace the echo command with your agent command and the example user ID with your Slack member ID.

```yaml
config:
  api:
    "POST /{channel}/{bot}/webhook":
      command: aux4 bot ingest --configFile config.yaml --config bot
      public: true
  bot:
    channels: [slack]
    bots:
      support:
        channel: slack
        command: echo
        credentialsFile: /run/secrets/support.json
        allowedUsers: ["U123EXAMPLE"]
```

Use the private app JSON saved by community/slack after installation. It must contain installationToken and signingSecret. Its workspace and appId fields restrict events to that installation. Mount it read-only for both the API and worker. Alternatively, replace credentialsFile with the following secret references.

```yaml
        signingSecret: ${SLACK_SIGNING_SECRET}
        token: ${SLACK_BOT_TOKEN}
        teamId: T123EXAMPLE
        appId: A123EXAMPLE
```

A community/slack bot login file can replace token via tokenFile. No interactive login runs in the worker. Keep credentials out of source control. Use allowedChannels to restrict conversation IDs and botUserId to identify the bot's own mentions. Omitting an allowlist permits all IDs in that category. An empty list permits none.

## Connect Slack Events

Start the bot API, queue and worker. Set the Slack app's Events request URL to the public HTTPS route ending in /slack/support/webhook, including any API prefix. Preserve the original request body and Slack signature headers. The adapter answers signed URL verification requests immediately.

Subscribe to message.im with im:history for DMs and optionally app_mention with app_mentions:read for mentions. Grant chat:write for replies, users:read for names, files:read for downloads and files:write for uploads. Channel thread history also needs channels:history or groups:history and conversation access. Reinstall after changing scopes. Invite the app to channels where it should respond.

A new DM receives a direct reply. Mentions start a thread and existing threads keep their parent timestamp. Bot posts, edits and unrelated channel messages are ignored. The engine deduplicates retries by event ID. The typing hook is a no-op.

This package supplies the channel hooks. It does not provision a Cloud service or modify the Slack app's subscriptions.

## Cloud configuration

The cloud.botProviders section of config.spec.yaml supplies the Slack setup form and signed webhook declaration to aux4/cloud-bot. Select a new or existing Slack app in the Bots screen. The host supplies the agent selector. Credential values are collected during setup and never stored in the schema.

Cloud requires explicit workspace-wide access or a list of permitted member IDs. Optionally restrict conversation IDs as well. Changing the access settings takes effect on subsequent deliveries.

## Sender, threads and files

Set `includeContext` to true to look up the sender and fetch earlier messages for a thread reply. The adapter includes the Slack member ID even if the name lookup fails. Context includes the root and up to nine other permitted messages from the returned page. A missing scope or partial page is reported in the context. In channels each included human message carries its own Slack member ID and available name, including comments by others in the thread. The allowlist controls who can invoke the agent. Earlier comments are quoted context only. Ordinary unmentioned channel messages do not trigger the bot.

Set `allowFileReplies` to true to turn fenced blocks with a language tag such as `file:summary.csv` into Slack attachments. Put the generated file content inside the fence and leave the comment outside. The adapter posts up to five files to the original destination, using the thread parent when present. File names cannot select local paths.

### Message reactions

With aux4/bot 0.2.17 or newer, enable allowReactions and set botUserId. The worker can add or remove a reaction on the triggering message via community/slack. Grant reactions:write. To receive reactions, grant reactions:read and subscribe to reaction_added and reaction_removed. Only reactions by permitted people to this bot's messages are forwarded. Existing installations need approval for added scopes. Thread replies include replyTo and a separate messageId for the exact message.
