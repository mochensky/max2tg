# max2tg

A bridge that mirrors messages from [MAX](https://max.ru) to [Telegram](https://telegram.org) in real time.

Мост для пересылки сообщений из мессенджера [MAX](https://max.ru) в [Telegram](https://telegram.org) в реальном времени.

## Documentation: 
 - ### [English](README/en/README.md)
 - ### [Русский](README/ru/README.md)

## Overview

max2tg connects to the MAX messenger WebSocket API using your account credentials and forwards incoming messages to one or more Telegram chats or topics. It handles text, photos, audio, video, files, forwarded messages, edits, and deletions.

## Quick start

You can download a ready-made build for your OS from the releases.

Or build the project manually:

```bash
git clone https://github.com/mochensky/max2tg
cd max2tg
go build -o max2tg .
./max2tg
```

Or run it in Docker:

```bash
curl -O https://raw.githubusercontent.com/mochensky/max2tg/main/docker-compose.yml
docker compose run --rm max2tg
docker compose up -d
```

On first run the program creates `data/config.yml` and `data/.env`. Fill in your credentials and re-run. See the full setup guide in the documentation linked above.

## Описание

max2tg — бот для пересылки сообщений из MAX в Telegram. Он подключается к MAX от имени вашего аккаунта, как веб-версия web.max.ru, и в реальном времени пересылает сообщения из чатов, групп и каналов MAX в Telegram-группы, каналы или топики.

Что умеет:

- пересылает текст, фото, видео, файлы, аудио и голосовые сообщения, пересланные сообщения и ответы;
- обновляет сообщения в Telegram при редактировании в MAX и помечает или удаляет их при удалении;
- сам создаёт топик в Telegram-группе для каждого нового чата MAX;
- после перезапуска или обрыва связи подгружает пропущенные сообщения;
- позволяет настроить внешний вид сообщений с помощью шаблонов;
- сообщает в личные сообщения Telegram, если сессия MAX истекла, и подхватывает новый токен без перезапуска;
- может отмечать пересланные сообщения прочитанными в MAX;
- работает через SOCKS5-прокси, поддерживает свой сервер Telegram Bot API и Docker.

## Быстрый старт

Готовые сборки для Windows и Linux можно скачать на странице [релизов](https://github.com/mochensky/max2tg/releases/latest).

Или соберите проект вручную:

```bash
git clone https://github.com/mochensky/max2tg
cd max2tg
go build -o max2tg .
./max2tg
```

Или запустите в Docker:

```bash
curl -O https://raw.githubusercontent.com/mochensky/max2tg/main/docker-compose.yml
docker compose run --rm max2tg
docker compose up -d
```

При первом запуске программа создаёт `data/config.yml` и `data/.env`. Укажите в них токен MAX, токен Telegram-бота и маршруты чатов, затем запустите программу снова. Полная инструкция по настройке — в [документации на русском](README/ru/README.md).

## License

MIT
