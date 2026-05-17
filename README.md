# LinkTracker

LinkTracker состоит из двух сервисов:

- `bot` - Telegram-бот, принимает команды пользователей и HTTP-обновления.
- `scrapper` - сервис отслеживания ссылок, периодически проверяет источники и отправляет уведомления в `bot`.

## Конфигурация

Используется схема:

1. значения по умолчанию в коде;
2. YAML-файл;
3. переменные окружения (имеют приоритет над YAML).

Для локального запуска через Docker Compose:

```bash
cp .env.example .env
```

И заполните секреты в `.env`, в первую очередь:

- `APP_BOT_TELEGRAM_TOKEN`
- `POSTGRES_PASSWORD`
- `VALKEY_PASSWORD`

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
POSTGRES_PASSWORD=change_me_postgres
VALKEY_PASSWORD=change_me_valkey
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
POSTGRES_PASSWORD=change_me_postgres
VALKEY_PASSWORD=change_me_valkey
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

## AI Agent Service


### Переменные окружения

| Переменная | Обязательная | Описание |
|---|---|---|
| `APP_AI_AGENT_SUMMARIZATION_YANDEX_TOKEN` | **да** | IAM/API-ключ Yandex Cloud |
| `APP_AI_AGENT_SUMMARIZATION_YANDEX_MODEL_URI` | да | URI модели, напр. `gpt://folder-id/yandexgpt-lite/latest` |
| `APP_AI_AGENT_KAFKA_IN_BROKERS` | нет | Брокеры (default: `kafka-1:9092,...`) |
| `APP_AI_AGENT_KAFKA_IN_SCHEMA_REGISTRY_URL` | нет | Schema Registry URL |
| `APP_AI_AGENT_KAFKA_OUT_SCHEMA_REGISTRY_URL` | нет | Schema Registry URL |
| `APP_AI_AGENT_CACHE_ENABLED` | нет | `true`/`false` (default: `true`) |
| `APP_AI_AGENT_CACHE_VALKEY_PASSWORD` | нет | Пароль Valkey |
| `APP_AI_AGENT_TELEMETRY_OTLP_ENDPOINT` | нет | OTLP endpoint; пустой = no-op |
| `APP_AI_AGENT_CONFIG_PATH` | нет | Путь к YAML (default: `configs/ai-agent.yaml`) |

### Запуск

```bash
cp .env.example .env
docker compose up --build ai-agent
```


## Reliability

В исходящих HTTP-клиентах (Bot↔Scrapper, Scrapper→GitHub/StackOverflow, Schema Registry) включена цепочка `circuit_breaker(retry(timeout))`:

- **Timeout** — per-attempt через `context.WithTimeout`, чтобы каждая попытка имела свой бюджет.
- **Retry** — `avast/retry-go`, повторяет на сетевых ошибках и `retryable_statuses` (по умолчанию 429, 502, 503, 504); прерывается на `gobreaker.ErrOpenState`.
- **Circuit Breaker** — `sony/gobreaker/v2`, по одному инстансу на каждую цель; тригерится по failure rate в скользящем окне.
- **Rate limiting** (входящие HTTP-серверы) — per-IP `golang.org/x/time/rate` middleware вокруг `mux`, при превышении возвращает `429` + `Retry-After`.
- **Fallback** на Kafka для `Scrapper → Bot`: при сетевой ошибке/5xx/CB-open сообщение публикуется в `link.updates` (включается через `bot.notifications.http.fallback.kafka_enabled` или env `APP_SCRAPPER_BOT_NOTIFICATIONS_HTTP_FALLBACK_KAFKA_ENABLED=true`).

Параметры конфигурируются YAML-блоком `reliability` (см. `configs/bot.yaml`, `configs/scrapper.yaml`) и `http.rate_limit` для серверов. Переопределяются env-переменными по тем же путям (`APP_BOT_*`, `APP_SCRAPPER_*`).

Telegram (`tgbotapi`) использует приватный `http.Client` и в обвязку не входит.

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

## Valkey Cluster

Локальный Valkey Cluster для разработки поднимается в `docker-compose.yml` как 3 primary-ноды без реплик. Ноды живут на общей compose bridge-сети и анонсируют себя по service-name, чтобы MOVED/ASK редиректы корректно резолвились DNS-ом у клиентов в той же сети (`scrapper`, `bot`):

- `valkey-7000:7000`
- `valkey-7001:7001`
- `valkey-7002:7002`

Хост-порты `7000/7001/7002` опубликованы для ad-hoc `valkey-cli` доступа.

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

## Нагрузочное тестирование

Для нагрузочного тестирования добавлены:

- `perf/sql/seed.sql` - SQL-сидинг PostgreSQL через `generate_series`;
- `perf/compose.loadtest.yaml` - compose override для нагрузочного режима;
- `perf/metadata-mock` - локальный mock metadata API;
- `perf/perfreport` - сборка сравнительного markdown-отчета;
- `perf/k6/links.js` - сценарий для `k6` в контейнере;
- `perf/run-one.sh`, `perf/run-all.sh` - сценарии запуска;
- `perf/README.md` - команды запуска и параметры.

Быстрый цикл для одного режима:

```bash
make perf-reset
make PERF_MODE=valkey perf-up
make PERF_MODE=valkey perf-seed
make PERF_MODE=valkey perf-run
```

После каждого `perf-run` автоматически сохраняются:

- `perf/results/<mode>-summary.json`
- `perf/results/report.md`

Режимы:

- `make perf-no-cache`
- `make perf-valkey`
- `make perf-csc`
- `make perf-all`
- `make perf-all-quick`
