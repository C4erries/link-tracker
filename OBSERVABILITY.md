# Наблюдаемость

## Метрики

### Scrapper (`job="scrapper"`, порт `:8081/metrics`)

| Метрика | Тип | Лейблы | Описание |
|---|---|---|---|
| `links_on_track_total` | Gauge | `tracked_source` | Количество отслеживаемых ссылок по домену |
| `request_duration_ms_total` | Histogram | `scope`, `scope_type` | Время выполнения операции в мс |
| `api_requests_total` | Counter | `source` | Входящие API-запросы |

Значения `scope`: `api`, `database`, `external_source`, `kafka`, `llm_agent`

### Bot (`job="bot"`, порт `:8011/metrics`)

| Метрика | Тип | Лейблы | Описание |
|---|---|---|---|
| `command_requests_total` | Counter | `command` | Обработанные команды Telegram |
| `command_duration_ms_total` | Histogram | `scope`, `scope_type` | Время выполнения операции в мс |
| `sent_notification_total` | Counter | - | Уведомления, отправленные пользователям |

Значения `scope`: `command_handler`, `scrapper_sync_api`

Оба сервиса также экспортируют метрики Go runtime и процесса через `collectors.NewGoCollector()` и `collectors.NewProcessCollector()`.

## Pull-модель (Prometheus)

Prometheus собирает метрики со всех целей каждые 15 с:

| Job | Цель |
|---|---|
| `scrapper` | `scrapper:8081` |
| `bot` | `bot:8011` |
| `prometheus` | `localhost:9090` |
| `pushgateway` | `pushgateway:9091` |

## Запуск стека мониторинга

```bash
# Скопировать и настроить env
cp .env
# Заполнить: POSTGRES_PASSWORD, APP_BOT_TELEGRAM_TOKEN, VALKEY_PASSWORD, ...

docker compose up -d --build
```

| Интерфейс | URL |
|---|---|
| Grafana | http://localhost:3000 (admin / admin) |
| Prometheus | http://localhost:9090 |
| Pushgateway | http://localhost:9092 |

## Дашборды

### RED-метрики (`red.json`)

Переменная `job` выбирает сервис (scrapper или bot). Панели:

- **Request Rate** - `sum(rate(api_requests_total[1m]))`
- **Error Rate** - HTTP 5xx / gRPC-ошибки
- **Duration p50/p95/p99** - перцентили гистограммы по scope `api`
- **Resident Memory** - RSS + heap_inuse
- **Goroutines** - `go_goroutines`

### Бизнес-метрики (`business.json`)

- **Bot Commands/s** - `rate(command_requests_total{job="bot"}[1m])`
- **Active Links by Source** - `links_on_track_total` по `tracked_source`
- **Sent Notifications/s** - `rate(sent_notification_total{job="bot"}[1m])`
- **External Scrape Duration** - p50/p95/p99 по домену источника
- **Command Handler Duration** - p50/p95/p99 по типу команды
- **DB Operation Duration** - p50/p95 по названию операции