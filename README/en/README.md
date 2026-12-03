# max2tg

A bridge between [MAX](https://max.ru) messenger and [Telegram](https://telegram.org). Connects to MAX via WebSocket on behalf of your account and forwards messages to specified Telegram chats or topics in real time.

## Features

- **Message forwarding** — text, photos, audio, voice messages, videos, files. Each message is displayed with the original sender's name.
- **Edit sync** — when a message is edited in MAX, the corresponding Telegram message updates automatically.
- **Deletion handling** — deleted messages are either removed from Telegram or marked with a `[Deleted ...]` label (configurable).
- **System events** — joining a chat, adding and removing members, chat creation.
- **History sync** — on startup and after reconnection, missed messages are fetched and forwarded.
- **Routing** — each MAX chat can be directed to a separate Telegram chat or topic.
- **Automatic topic creation** — for new MAX chats the bot creates a topic in a Telegram group by itself and saves the route to the config.
- **Auto-reconnect** — on connection loss, the bot reconnects with exponential backoff.
- **Debug notifications** — optionally sends personal Telegram messages on disconnect, reconnect and MAX session expiration.
- **Customizable message format** — the look of every message is defined by templates with variables and HTML markup.
- **Session recovery without restart** — when the MAX session expires, the bot reports it and picks up a new token from `.env` by itself.
- **Browser-like behavior** — the binary protocol, headers and requests repeat the MAX web client, MAX and Yandex Browser versions are updated automatically at startup.
- **Web client emulation** — optionally the bot sends the same service requests as a real browser.
- **Reading messages** — optionally the bot marks forwarded messages as read in MAX.
- **Logging** — each run writes a separate log file.
- **Sending media without saving to disk** — by default, media from MAX is streamed to Telegram without saving it to disk; saving can be enabled in the settings.
- **Download cleanup** — downloaded media can be deleted automatically by age or by a folder size limit.
- **Self-hosted Telegram Bot API** — support for a self-hosted Telegram Bot API server and configurable file size limits (up to 2000 MB).
- **Docker** — a ready-made image and `docker-compose.yml` for quick deployment.

## Requirements

- A MAX account
- A Telegram bot token (get one from [@BotFather](https://t.me/BotFather))
- Go 1.21+ (only needed when building from source; not required for pre-built binaries)
- Very low resource usage: typically under 48 MB RAM and under 3% of a single CPU core

## Installation

### Option 1: Download a pre-built binary (recommended)

Go to the [releases page](https://github.com/mochensky/max2tg/releases/latest) and download the binary for your OS:

- `max2tg-linux-amd64` — Linux (x86-64)
- `max2tg-linux-arm64` — Linux (ARM64)
- `max2tg-windows-amd64.exe` — Windows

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

See the [Running in Docker](#running-in-docker) section.

## Getting MAX credentials

You need two values: a **token** and a **device ID**. Both are stored in your browser's local storage after logging in.

1. Open [web.max.ru](https://web.max.ru) and sign in to your account.
2. Press `F12` (or `Ctrl+Shift+I`) to open DevTools.
3. Go to the **Application** tab (Chrome/Edge) or **Storage** tab (Firefox).
4. Open **Local Storage** → `https://web.max.ru`.
5. Find the key `__oneme_auth` — inside it, find the `token` field. This is your `MAX_TOKEN`.
6. Find the key `__oneme_device_id`. This is your `MAX_DEVICE_ID`.

> **Important:** the token is tied to your browser session. If you log out of MAX in the browser, the token becomes invalid and you will need to get a new one.

## Setup

### Step 1: First run

On first run, the program creates the configuration files and exits.

**Linux:**

```bash
chmod +x max2tg-linux-amd64
./max2tg-linux-amd64
```

**Windows:** run from the command line rather than double-clicking — otherwise the window closes immediately and you won't see any output:

```cmd
cd C:\path\to\max2tg
max2tg-windows-amd64.exe
```

After the first run you will see:

```
Created default config at data/config.yml
Created .env file at data/.env, please fill in your credentials
```

### Step 2: Fill in `data/.env`

Open `data/.env` in any text editor and fill in the values:

```env
MAX_TOKEN=your_token_from_local_storage
MAX_DEVICE_ID=your_device_id_from_local_storage
TG_TOKEN=your_telegram_bot_token
TG_DEBUG_USER_ID=your_telegram_user_id
```

`TG_DEBUG_USER_ID` is optional. If set, the bot will send you personal messages on disconnect, reconnect and MAX session expiration. You can find your ID via [@userinfobot](https://t.me/userinfobot).

### Step 3: Create a Telegram bot

1. Open [@BotFather](https://t.me/BotFather) in Telegram.
2. Send `/newbot` and follow the instructions.
3. Copy the token into the `TG_TOKEN` field in your `.env` file.
4. Add the bot to the target Telegram group or channel.
5. Grant the bot administrator rights.

### Step 4: Configure routes in `data/config.yml`

The `chats` section maps each MAX chat to a Telegram destination. At least one route is required, or [automatic topic creation](#automatic-topic-creation) must be enabled.

```yaml
chats:
  # Route MAX chat 123456789 to a Telegram group/channel (no topic)
  - max_chat_id: 123456789
    telegram_chat_id: -1001234567890
    telegram_topic_id: 0

  # Route MAX chat 987654321 to topic #5 of a group
  - max_chat_id: 987654321
    telegram_chat_id: -1009876543210
    telegram_topic_id: 5
```

**How to find `max_chat_id`:** open the chat on [web.max.ru](https://web.max.ru) — the ID will be in the URL.

**How to find `telegram_chat_id`:** add [@getidsbot](https://t.me/getidsbot) to the group, or use a third-party Telegram client. Group and channel IDs are negative numbers like `-1001234567890`.

### Step 5: Run

**Linux:**

```bash
./max2tg-linux-amd64
```

**Windows:**

```cmd
cd C:\path\to\max2tg
max2tg-windows-amd64.exe
```

On a successful start you will see:

```
[16.04.2026 12:00:00] Starting max2tg 1.5.0...
[16.04.2026 12:00:00] Application is up to date (1.5.0)
[16.04.2026 12:00:01] Connected to WebSocket
[16.04.2026 12:00:01] Connected as Ivan (ID: 12345678)
```

Press `Ctrl+C` in the terminal to stop.

## Deploying on a VPS / server

Running max2tg on a Linux server keeps it online 24/7. Below is a minimal `systemd` setup.

### 1. Upload the binary to the server

```bash
scp max2tg-linux-amd64 user@your-server:/opt/max2tg/max2tg-linux-amd64
ssh user@your-server
chmod +x /opt/max2tg/max2tg-linux-amd64
```

### 2. Run once to generate the configuration files

```bash
cd /opt/max2tg
./max2tg-linux-amd64
```

Then fill in `/opt/max2tg/data/.env` and `/opt/max2tg/data/config.yml` as described above.

### 3. Create a systemd service

Create the file `/etc/systemd/system/max2tg.service`:

```ini
[Unit]
Description=max2tg
After=network.target

[Service]
Type=simple
User=your_linux_username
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

Log files are also written to `data/logs/` — each run gets its own file.

## Running on Windows as a service

To keep the bot running after closing the terminal, register it as a Windows service via [NSSM](https://nssm.cc):

```cmd
nssm install max2tg C:\path\to\max2tg\max2tg-windows-amd64.exe
nssm start max2tg
```

## Running in Docker

A ready-made image is published to `ghcr.io/mochensky/max2tg` with every release (for `amd64` and `arm64`). All data — config, `.env`, database, logs and downloads — is stored in the `data/` folder next to `docker-compose.yml`.

### 1. Download `docker-compose.yml`

```bash
mkdir max2tg && cd max2tg
curl -O https://raw.githubusercontent.com/mochensky/max2tg/main/docker-compose.yml
```

### 2. Run once to generate the configuration files

```bash
docker compose run --rm max2tg
```

`config.yml` and `.env` will appear in the `data/` folder. Fill them in as described above (steps 2–4).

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

If you want to build the image yourself, run this in the source folder:

```bash
docker build -t max2tg .
```

Then replace `image: ghcr.io/mochensky/max2tg:latest` with `image: max2tg` in `docker-compose.yml`.

## Configuration

All settings are stored in `data/config.yml`. Tokens (`MAX_TOKEN`, `MAX_DEVICE_ID`, `TG_TOKEN`, `TG_DEBUG_USER_ID`) go in `data/.env`.

```yaml
# Paths to data
env_path: "data/.env"
db_path: "data/database.db"
log_path: "data/logs"
download_path: "data/downloads"

# If false — media is streamed from MAX to Telegram and is not saved to disk
# If true — media from MAX is additionally saved to disk in download_path
save_media: false

# Automatic cleanup of the download folder (0 — disabled)
# Files older than this are deleted (e.g. 24h — one day, 168h — one week)
download_max_age: 0s
# Maximum size of the download folder in MB — when exceeded, the oldest files are deleted first
download_max_size_mb: 0
# How often to check the download folder
download_cleanup_interval: 1h0m0s

# Timezone for timestamps in logs and messages (IANA format)
# Examples: Europe/Moscow, America/New_York, Europe/Berlin, UTC
timezone: "Europe/Moscow"

# How many recent messages to check during history sync
sync_history_depth: 30

# If true — deleted messages are marked [Deleted ...] instead of being removed
save_deleted: true

# If true — messages exceeding Telegram limits are truncated instead of skipped
# Caption limit: 1024 chars, message limit: 4096 chars
truncate_long_messages: true

# Telegram Bot API server address (change it only if you use your own self-hosted server)
telegram_api_url: "https://api.telegram.org"

# Maximum size of media sent to Telegram in MB
# Larger files are not downloaded — a note with the file size is added to the message instead
telegram_file_size_limit_mb: 50
# Photos larger than this are sent as files
telegram_photo_size_limit_mb: 10

# Retry settings for Telegram API requests
max_retries: 5
base_retry_delay: 1s

# Retry settings for downloading media from MAX
media_download_max_retries: 5
media_download_retry_delay: 1s

# How long to wait for a WebSocket ping response before reconnecting
ping_timeout: 1m30s

# How often to retry authorization after the MAX session has expired
auth_retry_interval: 5m

# Full emulation of the MAX web client (more service requests, more traffic)
client_emulation: false

# Mark forwarded messages as read in MAX and the delay before marking
read_messages: false
read_messages_delay: 2s

# ID of a Telegram group with topics enabled for automatic topic creation (0 — disabled)
auto_topics_chat_id: 0
```

### Saving media to disk

By default (`save_media: false`) media from MAX is not saved to disk: photos, videos, files and audio are streamed from MAX to Telegram in small chunks, without loading the whole file into memory. The download folder stays empty.

If you want to keep copies of all media, enable saving:

```yaml
save_media: true
```

All media is then first streamed to `download_path` (`images/`, `videos/`, `files/`, `audio/`) and then streamed to Telegram the same way.

In both modes RAM usage does not depend on the file size — the bot can run even on low-memory devices, such as a router.

### Telegram limits

The public Telegram Bot API does not allow bots to send files larger than **50 MB**, or photos larger than **10 MB**. These limits are set by the `telegram_file_size_limit_mb` and `telegram_photo_size_limit_mb` settings:

- photos larger than `telegram_photo_size_limit_mb` are sent as files;
- media larger than `telegram_file_size_limit_mb` is not downloaded or sent — instead, a note with the file size is added to the message, e.g. `[Файл слишком много весит (200.2МБ)]`.

### Self-hosted Telegram Bot API server

If you use your own [Telegram Bot API](https://github.com/tdlib/telegram-bot-api) server running in `--local` mode, bots can send files up to **2000 MB**. Set your server address and raise the limit:

```yaml
telegram_api_url: "http://127.0.0.1:8081"
telegram_file_size_limit_mb: 2000
```

Media is streamed, so even multi-gigabyte files do not increase RAM usage.

### Download cleanup

With `save_media: true`, saved media is not deleted by default. To keep it from piling up on disk, you can enable automatic cleanup — by file age, by total folder size, or both at once.

```yaml
# Delete files older than a week
download_max_age: 168h

# Keep the download folder under 1 GB
download_max_size_mb: 1024

# Check the folder once an hour
download_cleanup_interval: 1h
```

Files downloaded less than 10 minutes ago are never deleted, so media that is being sent to Telegram right now is not removed.

### Automatic topic creation

The bot can create topics by itself for MAX chats that don't have a route yet: as soon as a message arrives from such a chat, the bot creates a new topic in a Telegram group named after the chat (for private chats — after the other person), forwards the message there and immediately saves the route to the `chats` section of `config.yml`.

What you need to do:

1. Enable topics in the Telegram group: **Manage group → Topics**.
2. Add the bot to the group as an administrator with the **Manage topics** right.
3. Set the group ID in `config.yml`:

```yaml
auto_topics_chat_id: -1001234567890
```

Created routes look the same as routes added manually — the bot adds a comment with the chat name above each of them:

```yaml
chats:
  # Ivan Ivanov
  - max_chat_id: 123456789
    telegram_chat_id: -1001234567890
    telegram_topic_id: 15
```

Topics are created for **all** MAX chats without a route, including private chats, groups and channels. A route can be changed manually — for example, to a different `telegram_topic_id`. If you remove a route from the config, the bot will create a new topic on the next message from that chat.

On startup the bot checks that topics are enabled in the specified group and writes a warning to the log if they are not.

### Message format

The look of every message the bot sends to Telegram is configured in the `message_format` section. Templates use the [Go text/template](https://pkg.go.dev/text/template) syntax and the result is sent to Telegram with HTML markup, so you can use `<b>`, `<i>`, `<u>`, `<s>`, `<code>`, `<blockquote>` and `<a href="...">` links. The defaults reproduce the format of previous versions. If a field is missing or empty, its default value is used.

```yaml
message_format:
  # Date and time format (Go layout: 02 — day, 01 — month, 2006 — year, 15 — hours, 04 — minutes, 05 — seconds)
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

  # Note about a file that exceeds the Telegram size limit
  file_too_large: '[Файл слишком много весит ({{.Size}})]'

  # Title of automatically created topics
  topic_title: '{{.Title}}'

  # Debug messages (sent without markup)
  debug:
    disconnected: 'Disconnected: {{.Reason}}'
    reconnected: 'Reconnected!'
    session_expired: 'MAX session is no longer valid ({{.Error}}). Update MAX_TOKEN in the .env file, the bot will pick it up automatically.'
    session_restored: 'MAX session restored!'
```

**Variables of the `message` template:**

| Variable | Description |
|---|---|
| `{{.Sender}}` | sender's name |
| `{{.SenderID}}` | sender's ID in MAX |
| `{{.ChatTitle}}` | MAX chat title (for private chats — the other person's name) |
| `{{.ChatID}}` | chat ID in MAX |
| `{{.MessageID}}` | message ID in MAX |
| `{{.Time}}` | sending time in the `time_format` format |
| `{{.Timestamp}}` | sending time as Unix time (seconds) |
| `{{.Edited}}` / `{{.EditTime}}` | whether the message was edited and when |
| `{{.Deleted}}` / `{{.DeleteTime}}` | whether the message was deleted and when (with `save_deleted: true`) |
| `{{.Forwarded}}` / `{{.ForwardedFrom}}` | whether the message is forwarded and from whom |
| `{{.Text}}` | message text (for forwarded messages — the text of the forwarded message) |
| `{{.MessageText}}` | the message's own text |
| `{{.ForwardedText}}` | text of the forwarded message |
| `{{.Reply}}` | whether the message is a reply |
| `{{.Attachments}}` | number of attachments |
| `{{.Notes}}` | list of notes (e.g. about files that are too large) |

The `event` template has `{{.Time}}`, `{{.Timestamp}}`, `{{.ChatTitle}}`, `{{.ChatID}}` and `{{.Text}}` — the event text from the `events` section. The `events` templates have `{{.Actor}}` (who performed the action), `{{.User}}` (the first participant), `{{.Users}}` (all participants joined with the separators) and `{{.Count}}` (number of participants). `file_too_large` has `{{.Size}}` and `{{.Bytes}}`, `topic_title` has `{{.Title}}` and `{{.ChatID}}`, `debug.disconnected` has `{{.Reason}}`, `debug.session_expired` has `{{.Error}}`.

Besides the standard text/template features (`if`, `else`, `range`, `eq`, `printf` and so on), the functions `upper`, `lower`, `trim`, `replace "old" "new" .Text`, `join ", " .Notes` and `formatTime "15:04" .Timestamp` are available.

Example of a compact format with the chat title and time without date:

```yaml
message_format:
  message: |-
    <b>{{.Sender}}</b> in "{{.ChatTitle}}" · {{formatTime "15:04" .Timestamp}}{{if .Edited}} · edited{{end}}{{if .Deleted}} · <s>deleted</s>{{end}}{{if .Forwarded}}
    <i>Forwarded from {{.ForwardedFrom}}</i>{{end}}{{range .Notes}}
    {{.}}{{end}}

    {{.Text}}
```

If a template contains a syntax error, the bot reports it at startup and does not start.

### MAX session expiration

If the MAX session is no longer valid (for example, you logged out of the account in the browser), the bot sends a message about it to the `TG_DEBUG_USER_ID` user once and keeps retrying authorization every `auth_retry_interval`. `MAX_TOKEN` and `MAX_DEVICE_ID` are re-read from the `.env` file before every attempt, so it is enough to put a new token there — there is no need to restart the bot. After a successful authorization you will receive a message that the session has been restored.

```yaml
auth_retry_interval: 5m
```

### MAX and browser versions

The bot introduces itself to MAX as the web client in Yandex Browser: the connection, headers and requests repeat a real browser. With `auto_update: true` (the default), on every start the bot gets the current MAX web client version from web.max.ru, the current Yandex Browser version from browser.yandex.ru and the Chromium version from the Google Version History API, and uses them instead of the values in the `user_agent` section. If the versions cannot be obtained, the values from the config are used.

```yaml
user_agent:
  auto_update: true
  user_agent: "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/158.0.0.0 YaBrowser/26.11.2.1267 Safari/537.36"
  sec_ch_ua: '"Chromium";v="158", "Not.A/Brand";v="24", "YaBrowser";v="26.11", "Yowser";v="2.5"'
  sec_ch_ua_platform: '"Windows"'
  accept_language: "ru,en;q=0.9"
  locale: "ru"
  device_locale: "ru"
  os_version: "Windows"
  device_name: "Yandex Browser 26.11.2.1267"
  app_version: "26.12.1"
  screen: "1080x1920 1.0x"
  timezone: "Europe/Moscow"
```

`User-Agent`, `sec-ch-ua` and `Accept-Language` are also added to all media requests, and additional headers for each media type are set in the `video_headers`, `audio_headers`, `photo_headers` and `file_headers` sections. Outdated default values from configs of previous versions are replaced with the current ones automatically.

### Web client emulation

By default the bot sends to MAX only the requests needed to forward messages. If `client_emulation` is enabled, after every connection the bot additionally sends the same service requests as the browser does when opening web.max.ru (chat list, folders, stickers, reactions, stories, contact presence), and during history sync it "opens" chats the same way the web client does. This makes the bot even harder to distinguish from a real browser, but slightly increases traffic.

```yaml
client_emulation: true
```

### Reading messages

By default the bot does not mark messages as read, so they stay unread in MAX until you open the chat. If `read_messages` is enabled, every message forwarded to Telegram is marked as read in MAX — the same way as if you had read it in the browser. The mark is sent after the `read_messages_delay` delay with a random part of up to a half of it added. Only messages from chats that have a route are marked.

```yaml
read_messages: true
read_messages_delay: 2s
```

### Proxy configuration

Only **SOCKS5** proxies are supported. The `username` and `password` fields are optional — only fill them in if your proxy requires authentication. Each block covers one connection: set `max: true` for MAX or `telegram: true` for Telegram.

```yaml
proxy:
  # Proxy for MAX
  - max: false
    host: "proxy.example.com"
    port: 1080
    username: "proxyuser"   # optional
    password: "proxypass"   # optional

  # Proxy for Telegram
  - telegram: false
    host: "proxy.example.com"
    port: 1080
    username: "proxyuser"   # optional
    password: "proxypass"   # optional
```

To enable a proxy, change `false` to `true` in the relevant block.

The `user_agent`, `video_headers`, `audio_headers`, `photo_headers`, and `file_headers` sections are pre-filled with working defaults and generally do not need to be changed.

## Project structure

```
├── src/
│   ├── client.go          — MAX client
│   ├── cleanup.go         — download folder cleanup
│   ├── config.go          — config loading and validation
│   ├── connection.go      — WebSocket connection and reconnection
│   ├── database.go        — SQLite: message ID mapping storage
│   ├── enums.go           — constants and types
│   ├── errors.go          — error types
│   ├── format.go          — message templates
│   ├── logger.go          — logging
│   ├── models.go          — data structures
│   ├── parser.go          — WebSocket API response parsing
│   ├── protocol.go        — MAX binary protocol (MessagePack, LZ4)
│   ├── proxy.go           — proxy support
│   ├── request_builder.go — WebSocket request builder
│   ├── safemap.go         — thread-safe maps
│   ├── sender.go          — Telegram API requests
│   ├── tzdata.go          — embedded timezone data
│   ├── utils.go           — media file downloading
│   ├── version.go         — version checking
│   └── versions.go        — automatic update of MAX and browser versions
├── Dockerfile             — Docker image build
├── docker-compose.yml     — running via Docker Compose
└── main.go                — entry point, event handlers
```