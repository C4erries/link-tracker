# LinkTracker

Минимальный каркас Telegram-бота для первого ДЗ.

## Как запустить

1. Создать `.env` в корне проекта:

```env
APP_TELEGRAM_TOKEN=your_token_here
APP_POLL_TIMEOUT_SEC=60
```

`APP_POLL_TIMEOUT_SEC` (optional)

2. Запуск бота:

```bash
make run_bot
```

или

```bash
go run ./cmd/bot
```