import argparse
import os
import re
import shutil
import sqlite3
import sys
from urllib.parse import quote

KEY_PATTERN = re.compile(r"^([A-Za-z_][A-Za-z0-9_]*):(.*)$")
FIELD_PATTERN = re.compile(r"^\s*-?\s*([A-Za-z_]+):\s*(.*?)\s*$")

REMOVED_KEYS = {
    "log_path",
    "chats",
    "proxy",
    "auto_topics_chat_id",
    "telegram_api_url",
    "telegram_file_size_limit_mb",
    "telegram_photo_size_limit_mb",
}

GENERAL_SECTION = """# EN: ===== 1. general settings of the program, they cannot be set inside an account =====
# RU: ===== 1. общие настройки программы, их нельзя указать внутри аккаунта =====
"""

ACCOUNTS_SECTION = """# EN: ===== 2. bots and accounts =====
# RU: ===== 2. боты и аккаунты =====
"""

SHARED_SECTION = """# EN: ===== 3. shared settings of accounts, every account can override them in the accounts section =====
# RU: ===== 3. общие настройки аккаунтов, каждый аккаунт может переопределить их в разделе accounts =====
"""

MEDIA_SECTION = """# EN: ===== 4. media, general settings of the program, they cannot be set inside an account =====
# RU: ===== 4. медиа, общие настройки программы, их нельзя указать внутри аккаунта =====
"""

JOINED_KEYS = {
    "db_path", "download_path", "read_messages_delay", "download_max_size_mb", "download_cleanup_interval",
    "media_download_retry_delay", "base_retry_delay",
}

CONFIG_ORDER = [
    GENERAL_SECTION,
    "env_path", "db_path", "download_path", "timezone", "LOG",
    ACCOUNTS_SECTION,
    "BOTS", "ACCOUNTS",
    SHARED_SECTION,
    "telegram_to_max", "ghost_mode", "read_messages", "read_messages_delay",
    "sync_history_depth", "save_deleted", "truncate_long_messages", "message_format",
    "PROXY", "auth_retry_interval", "ping_timeout", "client_emulation",
    "user_agent", "video_headers", "audio_headers", "photo_headers", "file_headers",
    MEDIA_SECTION,
    "save_media", "download_max_age", "download_max_size_mb", "download_cleanup_interval",
    "media_download_max_retries", "media_download_retry_delay", "max_retries", "base_retry_delay",
]

SCHEMA = [
    """CREATE TABLE accounts (
        id INTEGER PRIMARY KEY AUTOINCREMENT,
        name TEXT NOT NULL UNIQUE,
        max_user_id INTEGER NOT NULL DEFAULT 0,
        first_name TEXT NOT NULL DEFAULT '',
        last_name TEXT NOT NULL DEFAULT '',
        created_at INTEGER NOT NULL,
        updated_at INTEGER NOT NULL
    )""",
    """CREATE TABLE chats (
        account_id INTEGER NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
        max_chat_id INTEGER NOT NULL,
        type TEXT NOT NULL DEFAULT '',
        title TEXT NOT NULL DEFAULT '',
        telegram_chat_id INTEGER NOT NULL DEFAULT 0,
        telegram_topic_id INTEGER NOT NULL DEFAULT 0,
        updated_at INTEGER NOT NULL,
        PRIMARY KEY (account_id, max_chat_id)
    )""",
    """CREATE TABLE contacts (
        account_id INTEGER NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
        max_user_id INTEGER NOT NULL,
        first_name TEXT NOT NULL DEFAULT '',
        last_name TEXT NOT NULL DEFAULT '',
        updated_at INTEGER NOT NULL,
        PRIMARY KEY (account_id, max_user_id)
    )""",
    """CREATE TABLE messages (
        id INTEGER PRIMARY KEY AUTOINCREMENT,
        account_id INTEGER NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
        max_chat_id INTEGER NOT NULL,
        max_message_id INTEGER NOT NULL,
        max_sender_id INTEGER NOT NULL,
        direction TEXT NOT NULL,
        telegram_chat_id INTEGER NOT NULL,
        sent_at INTEGER NOT NULL,
        edited_at INTEGER NOT NULL DEFAULT 0,
        deleted_at INTEGER NOT NULL DEFAULT 0,
        UNIQUE (account_id, max_message_id)
    )""",
    """CREATE TABLE message_parts (
        message_id INTEGER NOT NULL REFERENCES messages (id) ON DELETE CASCADE,
        position INTEGER NOT NULL,
        telegram_message_id INTEGER NOT NULL,
        PRIMARY KEY (message_id, position)
    )""",
    "CREATE INDEX message_parts_telegram_message_id ON message_parts (telegram_message_id)",
    "CREATE INDEX messages_max_chat ON messages (account_id, max_chat_id, sent_at)",
]

LOG_BLOCK = """# EN: logging
# level: minimal level of messages: trace, debug, info, warn, error or off
# modules: levels of separate modules, the rest of modules use level
#   app - startup, updates and versions, max - connection to MAX, protocol - all WebSocket frames (trace level),
#   telegram - Telegram Bot API, bridge - forwarding of messages, media - downloading of media
# console and file: outputs of logs, every output has its own level and format (text or json)
# max_size_mb: a new file is started when the current one exceeds this size, max_files and max_age: how many and how old files are kept (0 = no limit)
# RU: логирование
# level: минимальный уровень сообщений: trace, debug, info, warn, error или off
# modules: уровни отдельных модулей, остальные модули используют level
#   app - запуск, обновления и версии, max - подключение к MAX, protocol - все кадры WebSocket (уровень trace),
#   telegram - Telegram Bot API, bridge - пересылка сообщений, media - скачивание медиа
# console и file: куда пишутся логи, у каждого вывода свой уровень и формат (text или json)
# max_size_mb: при превышении этого размера начинается новый файл, max_files и max_age: сколько и каких по возрасту файлов хранить (0 = без ограничений)
log:
  path: "{log_path}"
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
"""

GHOST_BLOCK = """# EN: ghost mode: the account is not shown as online in MAX, as if the browser tab is in the background
# RU: режим призрака: аккаунт не отображается в сети в MAX, как будто вкладка браузера свёрнута
ghost_mode: false
"""

TELEGRAM_TO_MAX_BLOCK = """# EN: sending messages from Telegram to MAX: messages written in a routed Telegram chat or topic are sent to the linked MAX chat from the account
# a reply to a message in Telegram becomes a reply to the same message in MAX, before sending the MAX chat is marked as read
# edited messages are edited in MAX too
# the bot must see messages of the group: disable the privacy mode in @BotFather or make the bot an administrator
# allowed_users: Telegram user IDs that are allowed to write to MAX, messages of other users are ignored
# typing: show "typing..." in MAX before sending, as a real user does
# show_online: in the ghost mode, show the account online for a minute after sending, as a real user who has just written a message
# RU: отправка сообщений из Telegram в MAX: сообщения, написанные в чате или топике Telegram с маршрутом, отправляются в связанный чат MAX от имени аккаунта
# ответ на сообщение в Telegram становится ответом на то же сообщение в MAX, перед отправкой чат MAX отмечается прочитанным
# отредактированные сообщения редактируются и в MAX
# бот должен видеть сообщения группы: отключите privacy mode в @BotFather или сделайте бота администратором
# allowed_users: ID пользователей Telegram, которым разрешено писать в MAX, сообщения остальных пользователей игнорируются
# typing: показывать «печатает...» в MAX перед отправкой, как это делает настоящий пользователь
# show_online: в режиме призрака показывать аккаунт в сети в течение минуты после отправки, как настоящего пользователя, который только что написал сообщение
telegram_to_max:
  enabled: false
  allowed_users: []
  typing: true
  show_online: false
"""

PROXY_BLOCK = """# EN: SOCKS5 proxy for MAX in the format socks5://user:password@host:port (empty = direct connection)
# RU: SOCKS5-прокси для MAX в формате socks5://user:password@host:port (пусто = прямое подключение)
proxy: "{proxy}"
"""

BOTS_BLOCK = """# EN: Telegram bots, every account sends messages through one of them, one bot can be used by several accounts
# RU: Telegram-боты, каждый аккаунт отправляет сообщения через одного из них, один бот может использоваться несколькими аккаунтами
bots:
  - name: "{bot}"
    token: "${{TG_TOKEN}}"
    api_url: "{api_url}"
    file_size_limit_mb: {file_limit}
    photo_size_limit_mb: {photo_limit}
    proxy: "{proxy}"
"""

ACCOUNTS_BLOCK = """# EN: MAX accounts, any shared setting from the top of the file can be overridden inside an account
# RU: аккаунты MAX, любую общую настройку из начала файла можно переопределить внутри аккаунта
accounts:
  - name: "{account}"
    token: "${{MAX_TOKEN}}"
    device_id: "${{MAX_DEVICE_ID}}"
    bot: "{bot}"
    debug_user_id: ${{TG_DEBUG_USER_ID}}
    auto_topics_chat_id: {auto_topics}
    chats:
{chats}
"""


def log(message):
    print(message)


def fail(message):
    print("Error: " + message, file=sys.stderr)
    sys.exit(1)


def unquote(value):
    value = value.strip()
    if value[:1] in ("'", '"'):
        quote_char = value[0]
        end = value.find(quote_char, 1)
        return value[1:end] if end != -1 else value[1:]
    return value.split(" #", 1)[0].strip()


def backup(path, suffix):
    target = path + suffix
    if os.path.exists(target):
        fail("backup %s already exists, remove it or restore it before running the migration again" % target)
    shutil.copy2(path, target)
    log("Backup: %s" % target)


class Block:
    def __init__(self, key, value, lines, leading):
        self.key = key
        self.value = value
        self.lines = lines
        self.leading = leading

    def body(self):
        return self.lines[1:]


def parse_blocks(text):
    lines = text.replace("\r\n", "\n").split("\n")
    blocks = []
    header = []
    pending = []
    current = None

    for line in lines:
        match = KEY_PATTERN.match(line)
        if match:
            leading = []
            while pending and pending[-1].startswith("#"):
                leading.insert(0, pending.pop())
            if current is not None:
                current.lines.extend(pending)
            else:
                header.extend(pending)
            pending = []
            current = Block(match.group(1), unquote(match.group(2)), [line], leading)
            blocks.append(current)
        elif current is not None and (line.startswith((" ", "\t", "-"))):
            current.lines.extend(pending)
            pending = []
            current.lines.append(line)
        else:
            pending.append(line)

    if current is not None:
        current.lines.extend(pending)
    else:
        header.extend(pending)
    return header, blocks


def strip_trailing(lines):
    lines = list(lines)
    while lines and lines[-1].strip() == "":
        lines.pop()
    return lines


def parse_proxies(block):
    proxies = {}
    current = None
    for line in block.body():
        match = FIELD_PATTERN.match(line)
        if not match:
            continue
        field, value = match.group(1), unquote(match.group(2))
        if line.lstrip().startswith("-"):
            current = {}
            if field in ("max", "telegram"):
                current["target"] = field
                current["enabled"] = value.lower() == "true"
                proxies[field] = current
            continue
        if current is not None:
            current[field] = value
    return proxies


def proxy_url(proxy):
    if not proxy or not proxy.get("enabled") or not proxy.get("host"):
        return ""
    auth = ""
    if proxy.get("username") or proxy.get("password"):
        auth = "%s:%s@" % (quote(proxy.get("username", ""), safe=""), quote(proxy.get("password", ""), safe=""))
    return "socks5://%s%s:%s" % (auth, proxy["host"], proxy.get("port", "1080"))


def parse_routes(block):
    routes = []
    current = None
    for line in block.body():
        if line.lstrip().startswith("#"):
            continue
        match = FIELD_PATTERN.match(line)
        if not match:
            continue
        if line.lstrip().startswith("-"):
            current = {}
            routes.append(current)
        if current is not None:
            current[match.group(1)] = unquote(match.group(2))
    return routes


def migrate_config(path, account, bot):
    with open(path, encoding="utf-8") as file:
        text = file.read()

    header, blocks = parse_blocks(text)
    keys = {block.key: block for block in blocks}

    if "accounts" in keys:
        log("Config %s is already in the 2.0.0 format, skipping" % path)
        return None

    def scalar(key, default):
        block = keys.get(key)
        return block.value if block is not None and block.value != "" else default

    proxies = parse_proxies(keys["proxy"]) if "proxy" in keys else {}
    chats = keys.get("chats")
    routes = parse_routes(chats) if chats is not None else []

    chat_lines = []
    if chats is not None:
        for line in strip_trailing(chats.body()):
            chat_lines.append(("    " + line) if line.strip() else "")
    if not any(line.strip() and not line.strip().startswith("#") for line in chat_lines):
        chat_lines.append("      []")

    generated = {
        "LOG": LOG_BLOCK.format(log_path=scalar("log_path", "data/logs")),
        "BOTS": BOTS_BLOCK.format(
            bot=bot,
            api_url=scalar("telegram_api_url", "https://api.telegram.org"),
            file_limit=scalar("telegram_file_size_limit_mb", "50"),
            photo_limit=scalar("telegram_photo_size_limit_mb", "10"),
            proxy=proxy_url(proxies.get("telegram")),
        ),
        "ACCOUNTS": ACCOUNTS_BLOCK.format(
            account=account,
            bot=bot,
            auto_topics=scalar("auto_topics_chat_id", "0"),
            chats="\n".join(chat_lines),
        ),
        "PROXY": PROXY_BLOCK.format(proxy=proxy_url(proxies.get("max"))),
        "telegram_to_max": TELEGRAM_TO_MAX_BLOCK,
        "ghost_mode": GHOST_BLOCK,
    }

    output = ["# max2tg 2.0.0", "# GitHub: https://github.com/mochensky/max2tg"]

    def add(lines, joined=False):
        if not joined:
            output.append("")
        output.extend(strip_trailing(lines))

    def add_block(block):
        add(block.leading + block.lines, joined=block.key in JOINED_KEYS and not block.leading and output[-1] != "")

    for item in CONFIG_ORDER:
        if item in keys:
            add_block(keys[item])
        elif item in generated:
            add(generated[item].split("\n"))
        elif item.startswith("#"):
            add(item.split("\n"))

    for block in blocks:
        if block.key not in CONFIG_ORDER and block.key not in REMOVED_KEYS:
            add_block(block)

    result = "\n".join(output).rstrip() + "\n"
    newline = "\r\n" if "\r\n" in text else "\n"

    backup(path, ".1.5.0.bak")
    with open(path, "w", encoding="utf-8", newline="") as file:
        file.write(result.replace("\n", newline))
    log("Config %s converted to the 2.0.0 format" % path)
    return {"env_path": scalar("env_path", "data/.env"), "db_path": scalar("db_path", "data/database.db"), "routes": routes}


def migrate_env(path):
    if not os.path.exists(path):
        log("File %s not found, skipping" % path)
        return
    with open(path, encoding="utf-8") as file:
        lines = file.read().split("\n")

    changed = False
    for i, line in enumerate(lines):
        if line.startswith("TG_DEBUG_USER_ID="):
            value = line.split("=", 1)[1].strip().strip('"').strip("'")
            if not re.fullmatch(r"-?\d+", value):
                lines[i] = "TG_DEBUG_USER_ID=0"
                changed = True

    if changed:
        backup(path, ".1.5.0.bak")
        with open(path, "w", encoding="utf-8", newline="") as file:
            file.write("\n".join(lines))
        log("TG_DEBUG_USER_ID in %s was not a number and was set to 0" % path)


def migrate_database(path, account, routes):
    if not os.path.exists(path):
        log("Database %s not found, skipping" % path)
        return

    source = sqlite3.connect(path)
    version = source.execute("PRAGMA user_version").fetchone()[0]
    columns = [row[1] for row in source.execute("PRAGMA table_info(messages)")]
    if version >= 2 or "account_id" in columns:
        source.close()
        log("Database %s is already in the 2.0.0 format, skipping" % path)
        return
    if "max_message_id" not in columns:
        source.close()
        fail("database %s has an unknown format" % path)

    rows = source.execute(
        "SELECT max_message_id, tg_message_id, max_sender_id, timestamp, edited_at FROM messages ORDER BY id"
    ).fetchall()
    source.close()

    max_chat_id, telegram_chat_id = 0, 0
    real_routes = [route for route in routes if route.get("max_chat_id") and route.get("telegram_chat_id")]
    if len(real_routes) == 1:
        max_chat_id = int(real_routes[0]["max_chat_id"])
        telegram_chat_id = int(real_routes[0]["telegram_chat_id"])

    temp_path = path + ".2.0.0.tmp"
    if os.path.exists(temp_path):
        os.remove(temp_path)

    target = sqlite3.connect(temp_path)
    for statement in SCHEMA:
        target.execute(statement)
    target.execute("INSERT INTO accounts (name, created_at, updated_at) VALUES (?, strftime('%s','now'), strftime('%s','now'))", (account,))
    account_id = target.execute("SELECT id FROM accounts WHERE name = ?", (account,)).fetchone()[0]

    migrated = 0
    for max_message_id, tg_message_id, max_sender_id, timestamp, edited_at in rows:
        if not max_message_id:
            continue
        cursor = target.execute(
            """INSERT OR IGNORE INTO messages (account_id, max_chat_id, max_message_id, max_sender_id, direction, telegram_chat_id, sent_at, edited_at)
            VALUES (?, ?, ?, ?, 'max_to_telegram', ?, ?, ?)""",
            (account_id, max_chat_id, max_message_id, max_sender_id or 0, telegram_chat_id, timestamp or 0, edited_at or 0),
        )
        if cursor.rowcount and tg_message_id:
            target.execute(
                "INSERT INTO message_parts (message_id, position, telegram_message_id) VALUES (?, 0, ?)",
                (cursor.lastrowid, tg_message_id),
            )
        migrated += cursor.rowcount
    target.execute("PRAGMA user_version = 2")
    target.commit()
    target.close()

    backup(path, ".1.5.0.bak")
    for suffix in ("-wal", "-shm"):
        if os.path.exists(path + suffix):
            os.remove(path + suffix)
    os.replace(temp_path, path)
    log("Database %s migrated: %d messages moved to account %s" % (path, migrated, account))
    if telegram_chat_id == 0 and real_routes:
        log("There are several routes in the config, so chats of old messages are unknown: replies and edits of them still work, but replies from Telegram to them do not")


def main():
    parser = argparse.ArgumentParser(description="Migration of max2tg data from 1.5.0 to 2.0.0")
    parser.add_argument("--config", default="data/config.yml", help="path to config.yml (default: data/config.yml)")
    parser.add_argument("--env", help="path to .env (default: env_path from config)")
    parser.add_argument("--db", help="path to the database (default: db_path from config)")
    parser.add_argument("--account", default="main", help="name of the MAX account in the new config (default: main)")
    parser.add_argument("--bot", default="main", help="name of the Telegram bot in the new config (default: main)")
    args = parser.parse_args()

    if not os.path.exists(args.config):
        fail("config %s not found" % args.config)

    result = migrate_config(args.config, args.account, args.bot)
    env_path = args.env or (result["env_path"] if result else "data/.env")
    db_path = args.db or (result["db_path"] if result else "data/database.db")

    migrate_env(env_path)
    migrate_database(db_path, args.account, result["routes"] if result else [])
    log("Done! Backups have the .1.5.0.bak suffix, check the new config and start max2tg 2.0.0")


if __name__ == "__main__":
    main()
