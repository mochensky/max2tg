# max2tg

![max2tg](../assets/banner_en.png)

A bridge between [MAX](https://max.ru) messenger and [Telegram](https://telegram.org). Connects to MAX via WebSocket on behalf of your accounts, just like the web.max.ru web client, forwards messages to Telegram chats and topics in real time and lets you reply from Telegram back to MAX.

## Contents

- **Getting started**
  - [Features](#features)
  - [Requirements](#requirements)
  - [Installation](#installation)
  - [Initial setup](#initial-setup)
- **Configuration**
  - [How the config works](#how-the-config-works)
  - [Multiple accounts](#multiple-accounts)
  - [Chat routes](#chat-routes)
  - [Automatic topic creation](#automatic-topic-creation)
- **Features**
  - [Sending messages from Telegram to MAX](#sending-messages-from-telegram-to-max)
  - [Ghost mode](#ghost-mode)
  - [Reading messages](#reading-messages)
  - [Message format](#message-format)
  - [Media and Telegram limits](#media-and-telegram-limits)
- **Connection and security**
  - [Proxy](#proxy)
  - [MAX session expiration](#max-session-expiration)
  - [MAX and browser versions](#max-and-browser-versions)
  - [Web client emulation](#web-client-emulation)
- **Maintenance**
  - [Logs](#logs)
  - [Database](#database)
  - [Upgrading from 1.x](#upgrading-from-1x)
- **Deployment**
  - [VPS / server (systemd)](#vps--server-systemd)
  - [Windows service](#windows-service)
  - [Docker](#docker)
- [Project structure](#project-structure)

## Features

![Forwarding from MAX to Telegram and replying back](../assets/preview_en.png)

**Forwarding from MAX to Telegram**

- **All message types** - formatted text, photos, videos, files, audio, voice messages, forwarded messages and replies, as well as stickers, contacts, locations, polls, calls and bot buttons with links.
- **Edits and deletions** - edited messages are updated in Telegram, deleted ones are removed or marked with a `[Deleted ...]` label.
- **System events** - joining a chat, adding and removing members, chat creation, a new title or photo, pinning a message.
- **History sync** - on startup and after reconnection, missed messages are fetched and forwarded.
- **Lossless queue** - messages of every chat arrive in Telegram strictly in order, and when Telegram limits the bot or is unavailable, they wait in the queue instead of being lost.
- **Routing** - each MAX chat goes to its own Telegram chat or topic, and for new chats the bot creates topics by itself.
- **Customizable format** - the look of messages is defined by templates with variables and HTML markup.

**Sending from Telegram to MAX**

- **Replies from Telegram** - messages from Telegram are sent to MAX on behalf of the account, a reply stays a reply.
- **Media and albums** - photos, videos, files and voice messages, as well as whole albums.
- **Edits** - editing a message in Telegram changes it in MAX too.
- **Like a real user** - before sending, the chat is marked as read and "typing..." is shown.

**Accounts and security**

- **Multiple MAX accounts** - each one has its own routes, bot, proxy, browser, message format and any other settings.
- **Multiple Telegram bots** - one bot can serve several accounts.
- **Ghost mode** - the account is not shown as online in MAX.
- **Browser-like behavior** - the binary protocol, headers and requests repeat the MAX web client, MAX and Yandex Browser versions are updated automatically.
- **Session recovery without restart** - when a session expires, the bot reports it and picks up a new token from `.env` by itself.
- **SOCKS5 proxy** - separately for MAX of each account and for each bot.

**Maintenance**

- **Flexible logs** - levels, modules, text or JSON, log rotation.
- **Media without saving to disk** - media is streamed, RAM usage does not depend on the file size.
- **Self-hosted Telegram Bot API** - files up to 2000 MB.
- **Docker** - a ready-made image and `docker-compose.yml`.

## Requirements

- A MAX account
- A Telegram bot token (get one from [@BotFather](https://t.me/BotFather))
- Go 1.25+ (only when building from source, not needed for pre-built binaries)
- Minimum system requirements: usually less than 48 MB of RAM and less than 3% of one CPU core per account

## Installation

### Option 1: Download a pre-built binary (recommended)

Go to the [releases page](https://github.com/mochensky/max2tg/releases/latest) and download the binary for your OS:

- `max2tg-linux-amd64` - Linux (x86-64)
- `max2tg-linux-arm64` - Linux (ARM64)
- `max2tg-macos-arm64` - macOS (Apple Silicon)
- `max2tg-macos-amd64` - macOS (Intel)
- `max2tg-windows-amd64.exe` - Windows

### Option 2: Build from source

```bash
git clone https://github.com/mochensky/max2tg
cd max2tg
go build -o max2tg .
```

On Windows via PowerShell:

```powershell
.\build.ps1
```

### Option 3: Docker

See the [Docker](#docker) section.

## Initial setup

### Step 1: First run

On the first run the program creates the configuration files and exits.

**Linux:**

```bash
chmod +x max2tg-linux-amd64
./max2tg-linux-amd64
```

**macOS:** the binary is not signed by Apple, so remove the quarantine from the file before the first run. On an Intel Mac replace `arm64` with `amd64`:

```bash
xattr -d com.apple.quarantine max2tg-macos-arm64
chmod +x max2tg-macos-arm64
./max2tg-macos-arm64
```

**Windows:** run it from the command line rather than by double-clicking, otherwise the window closes right after the program exits and you will not see the messages:

```cmd
cd C:\path\to\max2tg
max2tg-windows-amd64.exe
```

After the first run you will see:

```
Created default config at data/config.yml
Failed to load config: created .env file at data/.env, please fill in your credentials
```

### Step 2: Get the MAX session credentials

Every account needs two values: a **token** and a **device ID**. Both are stored in the browser's local storage after you log in.

1. Open [web.max.ru](https://web.max.ru) and log in.
2. Press `F12` (or `Ctrl+Shift+I`) to open DevTools.
3. Go to the **Application** tab (Chrome/Edge) or **Storage** (Firefox).
4. Open **Local Storage** → `https://web.max.ru`.
5. Find the `__oneme_auth` key and the `token` field inside it. This is your `MAX_TOKEN`.
6. Find the `__oneme_device_id` key. This is your `MAX_DEVICE_ID`.

> [!IMPORTANT]
> The token is tied to the browser session. If you log out of MAX in the browser, the token becomes invalid and you will need to get a new one. To keep the session separate from your main one, log in to MAX in a separate browser profile and simply close the tab.

### Step 3: Create a Telegram bot

1. Open [@BotFather](https://t.me/BotFather) in Telegram.
2. Send `/newbot`, follow the instructions and copy the token.
3. Add the bot to the target Telegram group or channel and make it an administrator.

### Step 4: Fill in `data/.env`

```env
MAX_TOKEN=your_token_from_local_storage
MAX_DEVICE_ID=your_device_id_from_local_storage
TG_TOKEN=your_telegram_bot_token
TG_DEBUG_USER_ID=0
```

`TG_DEBUG_USER_ID` is optional. If you set your Telegram user ID, the bot will send you notifications about disconnections, reconnections and MAX session expiration. You can find your ID via [@userinfobot](https://t.me/userinfobot).

### Step 5: Configure routes in `data/config.yml`

Find the `accounts` section at the end of the config and add a route to `chats`: which MAX chat goes to which Telegram chat.

```yaml
accounts:
  - name: "main"
    token: "${MAX_TOKEN}"
    device_id: "${MAX_DEVICE_ID}"
    bot: "main"
    debug_user_id: ${TG_DEBUG_USER_ID}
    auto_topics_chat_id: 0
    chats:
      - max_chat_id: 123456789
        telegram_chat_id: -1001234567890
        telegram_topic_id: 0
```

See [Chat routes](#chat-routes) for details.

### Step 6: Run

```bash
./max2tg-linux-amd64
```

On a successful start you will see:

```
[07.12.2026 12:00:00] [INFO] [app] Starting max2tg 2.3.0...
[07.12.2026 12:00:00] [INFO] [app] Application is up to date (2.3.0)
[07.12.2026 12:00:00] [INFO] [app] Starting 1 account(s)
[07.12.2026 12:00:01] [INFO] [max] [main] Connected to WebSocket
[07.12.2026 12:00:01] [INFO] [bridge] [main] Connected as John (ID: 12345678)
```

Press `Ctrl+C` to stop.

## How the config works

All settings are stored in `data/config.yml`, tokens are stored in `data/.env`. The config is split into four parts in the same order as this documentation:

1. **General settings of the program** - paths, timezone and logs.
2. **Bots and accounts** - Telegram bots (`bots`) and MAX accounts (`accounts`) with their routes. This is where the main things are configured.
3. **Shared settings of accounts** - features, message format, connection and browser. These are default values for all accounts: **any** of them can be overridden inside an account.
4. **Media** - saving media to disk, download cleanup and retries.

Settings of the first and the fourth parts belong to the whole program and cannot be set inside an account: if, for example, you put `db_path` or `log` into an account, the bot reports an error at startup. The exception is `timezone`: an account can set its own timezone for the time in its messages, while logs always use the shared one.

Values like `${NAME}` are taken from the `.env` file (its path is set by `env_path`) or from environment variables. This way tokens are not stored in the config, so the config can be shown to others or kept in git. If a variable is used in the config but is not set, the bot reports it at startup.

**1. General settings of the program** (top level only)

```yaml
# Paths to data
env_path: "data/.env"
db_path: "data/database.db"
download_path: "data/downloads"

# Timezone for timestamps in logs and messages (IANA format: Europe/Moscow, UTC, etc.)
timezone: "Europe/Moscow"

# Logging, see "Logs"
log:
  path: "data/logs"
  level: info
```

**2. Bots and accounts**

```yaml
bots:
  - name: "main"
    token: "${TG_TOKEN}"
    api_url: "https://api.telegram.org"
    file_size_limit_mb: 50
    photo_size_limit_mb: 10
    proxy: ""

accounts:
  - name: "main"
    token: "${MAX_TOKEN}"
    device_id: "${MAX_DEVICE_ID}"
    bot: "main"
    debug_user_id: ${TG_DEBUG_USER_ID}
    auto_topics_chat_id: 0
    chats:
      - max_chat_id: 123456789
        telegram_chat_id: -1001234567890
        telegram_topic_id: 0
```

| Account field | Description |
|---|---|
| `name` | name of the account in logs and in the database, do not change it after the first start |
| `token`, `device_id` | MAX session credentials |
| `bot` | name of a bot from the `bots` section, can be omitted if there is only one bot |
| `debug_user_id` | Telegram user who receives notifications (0 - disabled) |
| `auto_topics_chat_id` | group for [automatic topic creation](#automatic-topic-creation) |
| `chats` | [chat routes](#chat-routes) |

**3. Shared settings of accounts** (any of them can be overridden in an account)

```yaml
# Sending messages from Telegram to MAX, see "Sending messages from Telegram to MAX"
telegram_to_max:
  enabled: false
  allowed_users: []
  typing: true
  show_online: false

# Ghost mode, see "Ghost mode"
ghost_mode: false

# Mark forwarded messages as read, see "Reading messages"
read_messages: false
read_messages_delay: 2s

# How many recent chat messages to check during history sync
sync_history_depth: 30

# Mark deleted messages with a [Deleted ...] label instead of removing them
save_deleted: true

# Attachments that cannot have a caption: with_sender, only_attachment or only_note, see "Other attachments"
attachments_without_caption: with_sender

# Truncate messages that are too long instead of skipping them (caption - 1024 chars, message - 4096)
truncate_long_messages: true

# Send long messages in full as several messages in a row, see "Long messages"
split_long_messages: false

# Message format, see "Message format"
message_format: ...

# SOCKS5 proxy for MAX, see "Proxy"
proxy: ""

# How often to retry authorization after the MAX session has expired, see "MAX session expiration"
auth_retry_interval: 5m0s

# How long to wait for a ping response before reconnecting
ping_timeout: 1m30s

# Full web client emulation, see "Web client emulation"
client_emulation: false

# Browser that the bot introduces itself as and headers of media requests, see "MAX and browser versions"
user_agent: ...
video_headers: ...
```

**4. Media** (top level only)

```yaml
# Whether to save media from MAX to disk, see "Media and Telegram limits"
save_media: false

# Automatic cleanup of the download folder (0 - disabled)
download_max_age: 0s
download_max_size_mb: 0
download_cleanup_interval: 1h0m0s

# Retries of downloading media from MAX and of sending to Telegram, see "Sending queue and Telegram limits"
media_download_max_retries: 5
media_download_retry_delay: 1s
max_retries: 5
base_retry_delay: 1s
```

If a setting is missing in the config, its default value is used, so the config can be really short.

## Multiple accounts

Every account can work through its own Telegram bot, with its own browser, its own message format, its own proxy - with any settings from the third part of the config. An account only needs the settings that differ from the shared ones: everything else is taken from the top. Overrides are merged with shared values, so, for example, you can change one field of `user_agent` and keep the rest shared.

Keep the tokens of every account and bot in `.env` under their own names:

```env
MAX_TOKEN=token_of_the_first_account
MAX_DEVICE_ID=device_id_of_the_first_account
WORK_MAX_TOKEN=token_of_the_second_account
WORK_MAX_DEVICE_ID=device_id_of_the_second_account
FAMILY_MAX_TOKEN=token_of_the_third_account
FAMILY_MAX_DEVICE_ID=device_id_of_the_third_account
TG_TOKEN=token_of_the_first_bot
WORK_TG_TOKEN=token_of_the_second_bot
```

```yaml
bots:
  - name: "main"
    token: "${TG_TOKEN}"
  - name: "work"
    token: "${WORK_TG_TOKEN}"
    proxy: "socks5://user:password@proxy.example.com:1080"

accounts:
  # Shared bot, shared browser and shared message format
  - name: "main"
    token: "${MAX_TOKEN}"
    device_id: "${MAX_DEVICE_ID}"
    bot: "main"
    chats:
      - max_chat_id: 123456789
        telegram_chat_id: -1001234567890
        telegram_topic_id: 0

  # Its own bot, proxy, browser and message format
  - name: "work"
    token: "${WORK_MAX_TOKEN}"
    device_id: "${WORK_MAX_DEVICE_ID}"
    bot: "work"
    proxy: "socks5://user:password@another-proxy.example.com:1080"
    timezone: "Asia/Yekaterinburg"
    user_agent:
      user_agent: "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/158.0.0.0 Safari/537.36"
      sec_ch_ua: '"Chromium";v="158", "Not.A/Brand";v="24", "Google Chrome";v="158"'
      device_name: "Google Chrome 158.0"
      screen: "1440x2560 1.0x"
    message_format:
      time_format: "15:04"
      message: |-
        <b>{{.Sender}}</b> · {{.Time}}

        {{.Text}}
    chats:
      - max_chat_id: 987654321
        telegram_chat_id: -1009876543210
        telegram_topic_id: 0

  # The same bot as the first account, but in ghost mode and with sending from Telegram
  - name: "family"
    token: "${FAMILY_MAX_TOKEN}"
    device_id: "${FAMILY_MAX_DEVICE_ID}"
    bot: "main"
    ghost_mode: true
    telegram_to_max:
      enabled: true
      allowed_users:
        - 123456789
    chats:
      - max_chat_id: 555555555
        telegram_chat_id: -1005555555555
        telegram_topic_id: 0
```

Every account works independently: it has its own MAX connection, its own reconnections, its own messages in the database and its own tag in logs (`[main]`, `[work]`, `[family]`). If one account cannot connect, the others keep working.

> [!TIP]
> It is better to use a separate `device_id` for every account and, if there are many accounts, a separate proxy, so that the accounts do not look like the same browser.

> [!NOTE]
> With `auto_update: true` the MAX version (`app_version`) is updated for all accounts, while the Yandex Browser and Chromium versions are put only into a User-Agent with `YaBrowser`. A custom User-Agent, such as Google Chrome, is not changed automatically.

## Chat routes

The `chats` section of an account links MAX chats with Telegram chats. At least one route is required, or [automatic topic creation](#automatic-topic-creation) must be enabled.

```yaml
chats:
  # MAX chat 123456789 to a Telegram group or channel without a topic
  - max_chat_id: 123456789
    telegram_chat_id: -1001234567890
    telegram_topic_id: 0

  # MAX chat 987654321 to topic #5 of a group
  - max_chat_id: 987654321
    telegram_chat_id: -1009876543210
    telegram_topic_id: 5
```

**How to find `max_chat_id`:** open the chat on [web.max.ru](https://web.max.ru), the ID is in the page address.

**How to find `telegram_chat_id`:** add [@getidsbot](https://t.me/getidsbot) to the group or use a third-party Telegram client. Group and channel IDs are negative numbers like `-1001234567890`. The topic ID can be seen in a link to any message of the topic.

## Automatic topic creation

The bot can create topics for MAX chats that have no route yet: as soon as a message arrives from such a chat, the bot creates a new topic in the group named after the chat (for private chats, after the other person), forwards the message there and saves the route to the database.

1. Enable topics in the Telegram group: **Manage group → Topics**.
2. Add the bot to the group as an administrator with the **Manage topics** right.
3. Set the group ID in the account:

```yaml
accounts:
  - name: "main"
    auto_topics_chat_id: -1001234567890
```

Topics are created for **all** MAX chats without a route, including private chats, groups and channels. Routes from the config take precedence over saved ones: to send a chat somewhere else, just add it to `chats`. The topic name is defined by the `message_format.topic_title` template.

At startup the bot checks that topics are enabled in the group and writes a warning to the log if they are not.

## Sending messages from Telegram to MAX

The bot can send messages in the other direction too: everything you write in a routed Telegram chat or topic is sent to the linked MAX chat on behalf of the account.

```yaml
telegram_to_max:
  enabled: true
  allowed_users:
    - 123456789
  typing: true
  show_online: false
```

- `allowed_users` - Telegram user IDs that are allowed to write to MAX. Messages of other group members are ignored, so the list is required.
- `typing` - show "typing..." in MAX before sending, the duration depends on the length of the text.
- `show_online` - works only in [ghost mode](#ghost-mode): after sending, the account appears online for a minute, as a real user who has just written a message. Disabled by default, so the account stays invisible even while sending.

What is supported:

| In Telegram | In MAX |
|---|---|
| a message in a chat or topic | a message in the linked chat |
| a reply to a message | a reply to the same message (if it is in the database) |
| bold, italic, underlined, strikethrough, monospace text, quotes, links | the same formatting |
| photos, videos, GIFs, video notes | photos and videos |
| files, music, voice messages | files |
| an album | one message with all attachments |
| editing a message | editing the message in MAX |

Before every message the bot "opens" the MAX chat and marks it as read, as a person does: a message is never sent into a chat with unread messages. If a message cannot be sent, the bot replies in Telegram with the reason (the `message_format.send_failed` template).

Requirements:

1. The bot must see messages of the group: disable the bot's **privacy mode** in [@BotFather](https://t.me/BotFather) (`/setprivacy` → `Disable`) or make the bot an administrator.
2. The bot cannot be used by another program at the same time: Telegram delivers updates to only one receiver.

> [!NOTE]
> Telegram does not notify bots about deleted messages, so deletions in Telegram are not carried over to MAX. The public Telegram Bot API lets bots download files only up to 20 MB, there is no such limit with a [self-hosted Bot API server](#media-and-telegram-limits). Stickers are not sent to MAX.

## Ghost mode

In ghost mode the account is not shown as online in MAX and stays "last seen recently" for others, as if the web.max.ru tab is in the background. Messages are forwarded as usual.

```yaml
ghost_mode: true
```

The setting can be enabled for all accounts at the top level of the config or only for a specific account.

When [sending from Telegram](#sending-messages-from-telegram-to-max), the account stays invisible by default too. If you want it to look like a real person who has just written a message, enable `telegram_to_max.show_online`: the account appears online for a minute and then becomes invisible again.

## Reading messages

By default the bot does not mark messages as read, so they stay unread in MAX until you open the chat. If `read_messages` is enabled, every message forwarded to Telegram is marked as read, just as if you had read it in the browser. The mark is sent after the `read_messages_delay` delay plus a random part of up to half of it.

```yaml
read_messages: true
read_messages_delay: 2s
```

Regardless of this setting, when [sending from Telegram](#sending-messages-from-telegram-to-max) the chat is always marked as read before sending.

## Message format

The look of all messages the bot sends to Telegram is configured in the `message_format` section. Templates use the [Go text/template](https://pkg.go.dev/text/template) syntax, the result is sent with Telegram HTML markup, so you can use `<b>`, `<i>`, `<u>`, `<s>`, `<code>`, `<blockquote>` and `<a href="...">` links. If a field is missing or empty, the default value is used.

```yaml
message_format:
  # Date and time format (Go layout: 02 - day, 01 - month, 2006 - year, 15 - hours, 04 - minutes, 05 - seconds)
  time_format: "02.01.2006 15:04:05"

  # Separators of user lists in system events ("Ivan, Peter and Anna")
  list_separator: ', '
  list_last_separator: ' и '

  # Regular message
  message: |-
    • {{.Sender}}
    • {{.Time}}{{if .Edited}}
    • [Редактировано {{.EditTime}}]{{end}}{{range .Notes}}
    • {{.}}{{end}}{{if .Forwarded}}
    • [Пересланное сообщение от {{.ForwardedFrom}}]{{end}}{{if .Deleted}}
    • [Удалено {{.DeleteTime}}]{{end}}

    {{.Text}}

  # System event
  event: |-
    • {{.Time}}

    {{.Text}}

  # Texts of system events
  events:
    join: '{{.User}} присоединился(-ась) к чату'
    add: '{{.Actor}} добавил(-а) {{.Users}} в чат'
    remove: '{{.Actor}} удалил(-а) {{.Users}} из чата'
    leave: '{{.Actor}} покинул(-а) чат'
    create: '{{.Actor}} создал(-а) новый чат'
    rename: '{{.Actor}} изменил(-а) название чата на "{{.Title}}"'
    photo: '{{.Actor}} изменил(-а) фото чата'
    pin: '{{.Actor}} закрепил(-а) сообщение'

  # Texts for attachments that are not sent as media, voice and video_note are used with only_note, poll_text when Telegram did not accept the poll
  attachments:
    sticker: '[Стикер]'
    voice: '[Голосовое сообщение]'
    video_note: '[Видеосообщение]'
    contact: 'Контакт: {{.Name}}{{if .Phone}}, {{.Phone}}{{end}}'
    location: '[Геопозиция]'
    poll: '[Опрос]'
    poll_text: |-
      Опрос: {{.Title}}{{range .Answers}}
      - {{.}}{{end}}
    music: 'Музыка: {{if .Artist}}{{.Artist}} - {{end}}{{.Title}}'
    call: '{{if .Video}}Видеозвонок{{else}}Звонок{{end}}{{if .Missed}} без ответа{{end}}{{if .URL}}: {{.URL}}{{end}}'
    link: '<a href="{{.URL}}">{{.Title}}</a>'
    story_reply: '[Ответ на историю]'
    unsupported: '[Вложение не поддерживается, откройте его в MAX]'

  # Reply to a deleted message when its text is no longer known
  deleted: '[Удалено {{.DeleteTime}}]'

  # Note about a file that exceeds the Telegram size limit
  file_too_large: '[Файл слишком много весит ({{.Size}})]'

  # Reply in Telegram when a message could not be sent to MAX
  send_failed: 'Не удалось отправить сообщение в MAX: {{.Error}}'

  # Name of automatically created topics
  topic_title: '{{.Title}}'

  # Notifications for debug_user_id (sent without markup)
  debug:
    disconnected: 'Disconnected: {{.Reason}}'
    reconnected: 'Reconnected!'
    session_expired: 'MAX session is no longer valid ({{.Error}}). Update MAX_TOKEN in the .env file, the bot will pick it up automatically.'
    session_restored: 'MAX session restored!'
```

**Variables of the `message` template:**

| Variable | Description |
|---|---|
| `{{.Sender}}` | sender name |
| `{{.SenderID}}` | sender ID in MAX |
| `{{.ChatTitle}}` | MAX chat title (for private chats - the other person's name) |
| `{{.ChatID}}` | chat ID in MAX |
| `{{.MessageID}}` | message ID in MAX |
| `{{.Time}}` | send time in the `time_format` format |
| `{{.Timestamp}}` | send time as Unix time (seconds) |
| `{{.Edited}}` / `{{.EditTime}}` | whether the message was edited and when |
| `{{.Deleted}}` / `{{.DeleteTime}}` | whether the message was deleted and when (with `save_deleted: true`) |
| `{{.Forwarded}}` / `{{.ForwardedFrom}}` | whether the message is forwarded and from whom |
| `{{.Text}}` | message text (for forwarded messages - the text of the forwarded message) |
| `{{.MessageText}}` | the message's own text |
| `{{.ForwardedText}}` | the text of the forwarded message |
| `{{.Reply}}` | whether the message is a reply |
| `{{.Attachments}}` | number of attachments |
| `{{.Notes}}` | list of notes (e.g. about files that are too large) |

**Variables of other templates:**

| Template | Variables |
|---|---|
| `event` | `{{.Time}}`, `{{.Timestamp}}`, `{{.ChatTitle}}`, `{{.ChatID}}`, `{{.Text}}` - event text from `events` |
| `events` | `{{.Actor}}` - who performed the action, `{{.User}}` - the first member, `{{.Users}}` - all members joined with separators, `{{.Count}}` - number of members, `{{.Title}}` - the new chat title (in `rename`) |
| `attachments.contact` | `{{.Name}}`, `{{.Phone}}` |
| `attachments.location` | `{{.Latitude}}`, `{{.Longitude}}` |
| `attachments.poll`, `attachments.poll_text` | `{{.Title}}`, `{{.Answers}}` - list of answers |
| `attachments.music` | `{{.Title}}`, `{{.Artist}}` |
| `attachments.call` | `{{.Video}}` - whether it is a video call, `{{.Missed}}` - whether it was not answered, `{{.URL}}` - link to the call |
| `attachments.link` | `{{.Title}}`, `{{.URL}}` |
| `attachments.unsupported` | `{{.Type}}` |
| `deleted` | `{{.DeleteTime}}`, `{{.Timestamp}}` |
| `file_too_large` | `{{.Size}}`, `{{.Bytes}}` |
| `send_failed` | `{{.Error}}` |
| `topic_title` | `{{.Title}}`, `{{.ChatID}}` |
| `debug.disconnected` | `{{.Reason}}` |
| `debug.session_expired` | `{{.Error}}` |

In addition to the standard text/template features (`if`, `else`, `range`, `eq`, `printf`, etc.), the functions `upper`, `lower`, `trim`, `replace "old" "new" .Text`, `join ", " .Notes` and `formatTime "15:04" .Timestamp` are available.

An example of a compact format with the chat title and time without the date:

```yaml
message_format:
  message: |-
    <b>{{.Sender}}</b> in "{{.ChatTitle}}" · {{formatTime "15:04" .Timestamp}}{{if .Edited}} · edited{{end}}{{if .Deleted}} · <s>deleted</s>{{end}}{{if .Forwarded}}
    <i>Forwarded from {{.ForwardedFrom}}</i>{{end}}{{range .Notes}}
    {{.}}{{end}}

    {{.Text}}
```

If a template has a syntax error, the bot reports it at startup and does not start.

## Media and Telegram limits

### Other attachments

Other attachments are carried over with what Telegram has for them, the rest is added to the text of the message. Stickers, voice and video messages, polls, locations and contact cards cannot have a caption with the sender in Telegram. How to send them is set by `attachments_without_caption`, for all accounts or for each one:

| Value | What comes to Telegram |
|---|---|
| `with_sender` (default) | a message with the sender and time, then the attachment |
| `only_attachment` | only the attachment, without the sender and time |
| `only_note` | only a message with the sender, time and a note, e.g. `[Стикер]` |

If the message has text or other attachments, with `only_attachment` the message with the sender is still sent, so that nothing is lost. The bot remembers all sent parts, so when a message is deleted in MAX they are deleted together (with `save_deleted: false`).

The texts are configured in the `message_format.attachments` section.

| In MAX | In Telegram |
|---|---|
| a sticker | the same sticker, an animated one stays animated, or a picture if Telegram did not accept it |
| a round video message | a video message, or a regular video if Telegram did not accept it |
| a GIF | a video without sound |
| a location | a note in the text and a point on the map |
| a contact | the name and phone in the text, and a contact card too if the phone is known |
| a poll | a Telegram poll with the same answers, or text if Telegram did not accept it. Votes in MAX and Telegram are not linked |
| music, a call, a reply to a story | text |
| a link preview | the link, if it is not in the text of the message |
| bot buttons with links | the same buttons under the message, or links in the text under an album. Other buttons are not carried over |

### Long messages

In Telegram a message cannot be longer than 4096 characters and a media caption cannot be longer than 1024. By default (`truncate_long_messages: true`) text that does not fit is truncated, and with `false` such a message is not sent.

To lose nothing, enable `split_long_messages: true`: the beginning of the text stays in the main message or the caption, and the rest comes in the next messages. The text is split at lines or spaces, the formatting is kept, and bot buttons are placed under the last part. When the message is edited in MAX, all parts are updated, extra ones are deleted and missing ones are added as a reply to the main message. When it is deleted with `save_deleted: false`, all parts are deleted.

### Deleted messages

With `save_deleted: true` a message deleted in MAX stays in Telegram with a note about the time of deletion. For some deletions MAX sends only the message IDs, so the bot remembers the last 3000 messages of the account. If the text of the message is no longer in memory, for example after a restart, the bot replies to it with a note from the `message_format.deleted` template instead of editing it. Attachments sent without the sender (`only_attachment`) are marked in the same way. With `save_deleted: false` the message is deleted from Telegram.

### Saving media to disk

By default (`save_media: false`) media from MAX is not saved to disk: photos, videos, files and audio are streamed from MAX to Telegram in small chunks, without loading the whole file into memory. If `save_media: true` is enabled, all media is first saved to `download_path` (`images/`, `videos/`, `files/`, `audio/`) and then sent to Telegram.

In both modes RAM usage does not depend on the file size, so the bot can run even on devices with little memory, such as a router.

### Download cleanup

With `save_media: true` saved media is not deleted by default. To keep it from piling up on disk, enable automatic cleanup by file age, by the total folder size or by both:

```yaml
download_max_age: 168h
download_max_size_mb: 1024
download_cleanup_interval: 1h
```

Files downloaded less than 10 minutes ago are never deleted, so media that is being sent to Telegram right now is not removed.

### Size limits

The public Telegram Bot API does not allow bots to send files larger than **50 MB** and photos larger than **10 MB**. These limits are set in the bot settings:

- photos larger than `photo_size_limit_mb` are sent as files;
- media larger than `file_size_limit_mb` is not downloaded or sent, instead a note with the file size is added to the message, e.g. `[Файл слишком много весит (200.2МБ)]`.

### Sending queue and Telegram limits

Messages of every MAX chat are sent to Telegram through their own queue, strictly in the order they were written. Edits and deletions join the same queue, so they are applied only after the message itself has been sent. Different chats are sent in parallel, and media of the next messages is downloaded in advance while the previous ones are being sent.

The bot keeps to the Telegram limits by itself: no more than 30 messages per second in total, 20 messages per minute to one group and about one message per second to one private chat. If Telegram still answers that there are too many requests (error 429), all accounts that use this bot wait for the time given by Telegram, and then the message is sent again. Such waiting is not counted as a failed attempt.

If Telegram is not available (no network or a server error), the queue waits and repeats the request with a growing pause, starting from `base_retry_delay` and up to one minute, until Telegram answers. `max_retries` only limits retries when media could not be read from MAX: after them the bot requests the media from MAX once again, and if that does not help, sends the text of the message without the media. Messages rejected by Telegram (for example, because of a markup error) are not sent again.

Albums with more than 10 media are split into several, and files are sent as a separate album from photos and videos, as Telegram requires.

The queue is kept in memory. On stop the bot waits until the current message is sent (no longer than 10 seconds), and the remaining messages from MAX will be sent by the history synchronization on the next start.

### Self-hosted Telegram Bot API

With a self-hosted [Telegram Bot API](https://github.com/tdlib/telegram-bot-api) server running in `--local` mode, the bot can send files up to **2000 MB** and download files from Telegram without the 20 MB limit. Set the server address and increase the limit in the bot settings:

```yaml
bots:
  - name: "main"
    token: "${TG_TOKEN}"
    api_url: "http://127.0.0.1:8081"
    file_size_limit_mb: 2000
```

## Proxy

**SOCKS5** proxies are supported. A proxy is set as one string in the `socks5://user:password@host:port` format, the username and password are optional. Special characters in the password must be encoded (e.g. `@` → `%40`).

```yaml
# Proxy for MAX: for all accounts at the top level or for a specific account
proxy: "socks5://user:password@proxy.example.com:1080"

bots:
  - name: "main"
    token: "${TG_TOKEN}"
    # Proxy for Telegram
    proxy: "socks5://proxy.example.com:1080"
```

Proxy passwords can also be kept in `.env`: `proxy: "socks5://user:${PROXY_PASSWORD}@proxy.example.com:1080"`.

## MAX session expiration

If a MAX session is no longer valid (e.g. you logged out of the account in the browser), the bot reports it once to `debug_user_id` and keeps retrying authorization every `auth_retry_interval`. Before every attempt the token and device ID of the account are re-read from the config and `.env`, so it is enough to put a new token there - no restart is needed. After a successful authorization you will receive a message that the session has been restored.

```yaml
auth_retry_interval: 5m
```

## MAX and browser versions

The bot introduces itself to MAX as the web client in Yandex Browser: the connection, headers and requests repeat a real browser. With `auto_update: true` (default) the bot gets the current MAX web client version from web.max.ru, the Yandex Browser version from browser.yandex.ru and the Chromium version from the Google Version History API at every start and uses them instead of the values in the `user_agent` section. Version requests go through the account's proxy. If the versions cannot be obtained, the values from the config are used.

```yaml
user_agent:
  auto_update: true
  user_agent: "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/159.0.0.0 YaBrowser/26.12.1.2556 Safari/537.36"
  sec_ch_ua: '"Chromium";v="159", "Not/A)Brand";v="8", "YaBrowser";v="26.12", "Yowser";v="2.5"'
  sec_ch_ua_platform: '"Windows"'
  accept_language: "ru,en;q=0.9"
  locale: "ru"
  device_locale: "ru"
  os_version: "Windows"
  device_name: "Yandex Browser 26.12.1.2556"
  app_version: "26.12.10"
  screen: "1080x1920 1.0x"
  timezone: "Europe/Moscow"
```

`User-Agent`, `sec-ch-ua` and `Accept-Language` are also added to all media requests, and additional headers for each media type are set in `video_headers`, `audio_headers`, `photo_headers` and `file_headers`. These sections are filled with working default values and usually do not need changes, outdated values from configs of previous versions are replaced with the current ones automatically.

## Web client emulation

By default the bot sends only the requests it needs to MAX. If `client_emulation` is enabled, after every connection the bot also sends the same service requests as the browser does when web.max.ru is opened (chat list, folders, stickers, reactions, stories, contact presence), and "opens" chats the same way as the web client does. This makes the bot even harder to distinguish from a real browser, but slightly increases traffic.

```yaml
client_emulation: true
```

## Logs

Logs are written to the console and to the `log.path` folder. Every line has a level, a module and an account:

```
[07.12.2026 12:00:01] [INFO] [bridge] [main] Message 117743899460782012 sent to Telegram with TG ID 1532
```

```yaml
log:
  path: "data/logs"
  level: info
  time_format: "02.01.2006 15:04:05"
  modules:
    protocol: info
  console:
    enabled: true
    level: trace
    format: text
    color: true
  file:
    enabled: true
    level: trace
    format: text
    max_size_mb: 50
    max_files: 30
    max_age: 0s
```

- `level` - minimal level of messages: `trace`, `debug`, `info`, `warn`, `error` or `off`.
- `modules` - levels of separate modules, the rest of modules use `level`:

| Module | What it logs |
|---|---|
| `app` | startup, updates, MAX and browser versions |
| `max` | connection to MAX, reconnections, authorization |
| `protocol` | all WebSocket frames in both directions (`trace` level) |
| `telegram` | Telegram Bot API requests |
| `bridge` | forwarding of messages in both directions |
| `media` | downloading of media and download cleanup |

- `console` and `file` - log outputs. Each one has its own level (e.g. only `info` to the console, but everything down to `debug` to the file) and format: `text` or `json` (one JSON object per line, handy for Loki, Grafana and similar systems).
- `color` - colored levels in the console.
- `max_size_mb` - a new file is started when the current one exceeds this size, `max_files` and `max_age` - how many and how old files are kept (0 - no limit).

To see all WebSocket frames while debugging, set the `protocol` module to `trace`:

```yaml
log:
  modules:
    protocol: trace
```

## Database

The SQLite database (`db_path`) stores:

- **accounts** - the name and the MAX profile of every account;
- **messages** - links between MAX and Telegram messages in both directions, including all parts of albums and voice messages, edit and deletion times;
- **chats** - chat titles and automatically created routes;
- **contacts** - names of MAX users, used when MAX temporarily does not respond.

The database is shared by all accounts, the data of every account is stored separately, so the same MAX chat can be forwarded by different accounts independently.

## Upgrading from 1.x

> [!WARNING]
> Version 2.0.0 changes the config format and the database schema. Version 2.0.0 will not start with the old files and will tell you to convert them.

The [`tools/migrate_1.5.0_to_2.0.0.py`](../../tools/migrate_1.5.0_to_2.0.0.py) script converts them. It only needs Python 3 without additional libraries. The script:

- moves the settings into the new format with the `main` account and the `main` bot, keeping all your values and comments;
- moves the routes into the account and the proxies into the new format;
- moves the messages into the new database schema (if there was only one route, the messages are linked to its chats right away);
- fixes `TG_DEBUG_USER_ID` in `.env` if it is not a number;
- makes copies of the files with the `.1.5.0.bak` suffix before changing them.

1. Stop max2tg.
2. Download the script to the program folder (next to the `data` folder) and run it:

```bash
python3 migrate_1.5.0_to_2.0.0.py
```

If the files are stored elsewhere or you want other names for the account and the bot:

```bash
python3 migrate_1.5.0_to_2.0.0.py --config data/config.yml --env data/.env --db data/database.db --account main --bot main
```

3. Check the new `data/config.yml` and start max2tg 2.0.0.

For Docker, run the script on the host in the folder with `docker-compose.yml`, then run `docker compose pull` and `docker compose up -d`.

## VPS / server (systemd)

Running max2tg on a Linux server keeps it working 24/7.

### 1. Upload the binary to the server

```bash
scp max2tg-linux-amd64 user@your-server:/opt/max2tg/max2tg-linux-amd64
ssh user@your-server
chmod +x /opt/max2tg/max2tg-linux-amd64
```

### 2. Run once to create the configuration files

```bash
cd /opt/max2tg
./max2tg-linux-amd64
```

Then fill in `/opt/max2tg/data/.env` and `/opt/max2tg/data/config.yml` as described in [Initial setup](#initial-setup).

### 3. Create a systemd service

Create the file `/etc/systemd/system/max2tg.service`:

```ini
[Unit]
Description=max2tg
After=network.target

[Service]
Type=simple
User=your_linux_user
WorkingDirectory=/opt/max2tg
ExecStart=/opt/max2tg/max2tg-linux-amd64
Restart=on-failure
RestartSec=10

[Install]
WantedBy=multi-user.target
```

### 4. Enable and start the service

```bash
sudo systemctl daemon-reload
sudo systemctl enable max2tg
sudo systemctl start max2tg
```

### Commands

```bash
# Check status
sudo systemctl status max2tg

# Stream logs in real time
sudo journalctl -u max2tg -f

# Restart after a config change
sudo systemctl restart max2tg

# Stop
sudo systemctl stop max2tg
```

## Windows service

To keep the bot running after the terminal is closed, register it as a Windows service with [NSSM](https://nssm.cc):

```cmd
nssm install max2tg C:\path\to\max2tg\max2tg-windows-amd64.exe
nssm set max2tg AppDirectory C:\path\to\max2tg
nssm start max2tg
```

## Docker

A ready-made image is published to `ghcr.io/mochensky/max2tg` with every release (for `amd64` and `arm64`). All data - the config, `.env`, the database, logs and downloads - is stored in the `data/` folder next to `docker-compose.yml`.

### 1. Download `docker-compose.yml`

```bash
mkdir max2tg && cd max2tg
curl -O https://raw.githubusercontent.com/mochensky/max2tg/main/docker-compose.yml
```

### 2. Run once to create the configuration files

```bash
docker compose run --rm max2tg
```

`config.yml` and `.env` will appear in the `data/` folder. Fill them in as described in [Initial setup](#initial-setup).

### 3. Start the container

```bash
docker compose up -d
```

The container restarts automatically on failure and after a server reboot.

### Commands

```bash
# Stream logs in real time
docker compose logs -f

# Restart after a config change
docker compose restart

# Update to the latest version
docker compose pull
docker compose up -d

# Stop
docker compose down
```

### Building the image from source

```bash
docker build -t max2tg .
```

Then replace `image: ghcr.io/mochensky/max2tg:latest` with `image: max2tg` in `docker-compose.yml`.

## Project structure

```
├── src/
│   ├── attachments.go      - stickers, contacts, polls and other attachments
│   ├── bridge.go           - forwarding of messages from MAX to Telegram
│   ├── cleanup.go          - download folder cleanup
│   ├── client.go           - MAX client
│   ├── config.go           - config loading and validation, accounts and bots
│   ├── connection.go       - WebSocket connection and reconnection
│   ├── database.go         - SQLite: accounts, messages, chats and contacts
│   ├── enums.go            - constants and types
│   ├── errors.go           - error types
│   ├── format.go           - message templates
│   ├── logger.go           - logging
│   ├── max_queue.go        - queue for sending messages from MAX to Telegram
│   ├── max_send.go         - sending and editing messages in MAX
│   ├── max_upload.go       - uploading media to MAX
│   ├── models.go           - data structures
│   ├── parser.go           - parsing of WebSocket API responses
│   ├── protocol.go         - MAX binary protocol (MessagePack, LZ4)
│   ├── proxy.go            - proxy
│   ├── request_builder.go  - building WebSocket requests
│   ├── safemap.go          - thread-safe maps
│   ├── sender.go           - Telegram Bot API requests
│   ├── telegram_limiter.go - keeping to the Telegram limits
│   ├── telegram_to_max.go  - sending messages from Telegram to MAX
│   ├── telegram_updates.go - receiving messages from Telegram
│   ├── text.go             - length, truncation and splitting of text
│   ├── tzdata.go           - embedded timezone data
│   ├── utils.go            - downloading media from MAX
│   ├── version.go          - update check
│   └── versions.go         - automatic update of MAX and browser versions
├── tools/
│   └── migrate_1.5.0_to_2.0.0.py - data migration from 1.5.0
├── Dockerfile              - Docker image build
├── docker-compose.yml      - running with Docker Compose
└── main.go                 - entry point, starting accounts and bots
```
