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
- `APP_BOT_SCRAPPER_TRANSPORT`
- `APP_BOT_SCRAPPER_HTTP_BASE_URL`
- `APP_BOT_SCRAPPER_GRPC_TARGET`
- `APP_BOT_SCRAPPER_TIMEOUT_SEC`
- `APP_BOT_NOTIFICATIONS_TRANSPORT`
- `APP_BOT_HTTP_ADDR`
- `APP_BOT_GRPC_ADDR`

Пример `.env`:

```env
APP_BOT_TELEGRAM_TOKEN=your_token_here
APP_BOT_CONFIG_PATH=configs/bot.yaml
APP_BOT_SCRAPPER_TRANSPORT=grpc
APP_BOT_SCRAPPER_GRPC_TARGET=localhost:8091
APP_BOT_SCRAPPER_TIMEOUT_SEC=10
APP_BOT_NOTIFICATIONS_TRANSPORT=grpc
APP_BOT_HTTP_ADDR=:8080
APP_BOT_GRPC_ADDR=:8090
```

Если для `bot` нужен proxy в Docker, добавьте в `.env`:

```env
BOT_HTTP_PROXY=http://host.docker.internal:10809
BOT_HTTPS_PROXY=http://host.docker.internal:10809
BOT_ALL_PROXY=socks5://host.docker.internal:10808
BOT_NO_PROXY=localhost,127.0.0.1,bot,scrapper,postgres,kafka-1,kafka-2,kafka-3,schema-registry
```

### Scrapper

YAML по умолчанию: `configs/scrapper.yaml`.

Переменные окружения:

- `APP_SCRAPPER_CONFIG_PATH` - опционально, путь к YAML-конфигу.
- `APP_SCRAPPER_API_TRANSPORT`
- `APP_SCRAPPER_HTTP_ADDR`
- `APP_SCRAPPER_GRPC_ADDR`
- `APP_SCRAPPER_BOT_NOTIFICATIONS_TRANSPORT`
- `APP_SCRAPPER_BOT_NOTIFICATIONS_HTTP_BASE_URL`
- `APP_SCRAPPER_BOT_NOTIFICATIONS_GRPC_TARGET`
- `APP_SCRAPPER_BOT_NOTIFICATIONS_TIMEOUT_SEC`
- `APP_SCRAPPER_METADATA_TIMEOUT_SEC`
- `APP_SCRAPPER_SCHEDULER_CHECK_INTERVAL_SEC`
- `APP_SCRAPPER_METADATA_GITHUB_TOKEN`
- `APP_SCRAPPER_METADATA_GITHUB_BASE_URL`
- `APP_SCRAPPER_METADATA_STACKOVERFLOW_BASE_URL`

Пример `.env`:

```env
APP_SCRAPPER_API_TRANSPORT=grpc
APP_SCRAPPER_HTTP_ADDR=:8081
APP_SCRAPPER_GRPC_ADDR=:8091
APP_SCRAPPER_BOT_NOTIFICATIONS_TRANSPORT=grpc
APP_SCRAPPER_BOT_NOTIFICATIONS_GRPC_TARGET=localhost:8090
APP_SCRAPPER_BOT_NOTIFICATIONS_TIMEOUT_SEC=5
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
