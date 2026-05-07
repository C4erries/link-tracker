# LinkTracker

LinkTracker состоит из двух сервисов:

- `bot` - Telegram-бот, принимает команды пользователей и HTTP-обновления.
- `scrapper` - сервис отслеживания ссылок, периодически проверяет источники и отправляет уведомления в `bot`.

## Конфигурация

Используется схема:

1. значения по умолчанию в коде;
2. YAML-файл;
3. переменные окружения (имеют приоритет над YAML).

### Bot

YAML по умолчанию: `configs/bot.yaml`.

Переменные окружения:

- `APP_BOT_TELEGRAM_TOKEN` - обязательная.
- `APP_BOT_CONFIG_PATH` - опционально, путь к YAML-конфигу.

Пример `.env`:

```env
APP_BOT_TELEGRAM_TOKEN=your_token_here
APP_BOT_CONFIG_PATH=configs/bot.yaml
```

### Scrapper

YAML по умолчанию: `configs/scrapper.yaml`.

Переменные окружения:

- `APP_SCRAPPER_CONFIG_PATH` - опционально, путь к YAML-конфигу.
- `APP_SCRAPPER_HTTP_ADDR`
- `APP_SCRAPPER_BOT_HTTP_BASE_URL`
- `APP_SCRAPPER_BOT_TIMEOUT_SEC`
- `APP_SCRAPPER_METADATA_TIMEOUT_SEC`
- `APP_SCRAPPER_SCHEDULER_CHECK_INTERVAL_SEC`
- `APP_SCRAPPER_METADATA_GITHUB_TOKEN`
- `APP_SCRAPPER_METADATA_GITHUB_BASE_URL`
- `APP_SCRAPPER_METADATA_STACKOVERFLOW_BASE_URL`

Пример `.env`:

```env
APP_SCRAPPER_HTTP_ADDR=:8081
APP_SCRAPPER_BOT_HTTP_BASE_URL=http://localhost:8080
APP_SCRAPPER_BOT_TIMEOUT_SEC=5
APP_SCRAPPER_METADATA_TIMEOUT_SEC=5
APP_SCRAPPER_SCHEDULER_CHECK_INTERVAL_SEC=60
APP_SCRAPPER_METADATA_GITHUB_TOKEN=
APP_SCRAPPER_METADATA_GITHUB_BASE_URL=
APP_SCRAPPER_METADATA_STACKOVERFLOW_BASE_URL=
APP_SCRAPPER_CONFIG_PATH=configs/scrapper.yaml
```

## Запуск приложения

Рекомендуемый порядок запуска:

1. `scrapper`
2. `bot`

Через Make:

```bash
make run_scrapper
make run_bot
```

Напрямую через Go:

```bash
go run ./cmd/scrapper
go run ./cmd/bot
```

## Тесты

```bash
make test
```

или

```bash
go test ./...
```

## Интеграционные тесты (Testcontainers)

```bash
make test-integration
```

Notes:
- В этом режиме TelegramAPI выключен с помощью `APP_BOT_TELEGRAM_ENABLED=false`.
