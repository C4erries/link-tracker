# Load Testing

Набор для нагрузочного тестирования состоит из трех частей:

- `perf/compose.loadtest.yaml` - compose override для нагрузочного стенда.
- `perf/metadata-mock` - локальный mock для GitHub/StackOverflow metadata API.
- `perf/run-one.sh` и `perf/run-all.sh` - сценарии запуска.
- `perf/sql/seed.sql` - SQL-сидинг PostgreSQL через `generate_series`.
- `perf/perfreport` - сводный отчет по готовым summary-файлам.
- `perf/k6/links.js` - сценарий нагрузки для `GET /links`, `POST /links`, `DELETE /links`.

Для load-test режима `Makefile` использует:

- базовый `docker-compose.yml`;
- override `perf/compose.loadtest.yaml`;
- поднимает Valkey cluster в host network;
- переопределяет `VALKEY_BIND_ADDRESS=0.0.0.0`;
- выставляет `VALKEY_CLUSTER_ANNOUNCE_IP` в host gateway bridge-сети;
- дает `scrapper` seed-адреса `host.docker.internal:7000,7001,7002`.
- запускает `k6` в отдельном контейнере.

Для perf-стенда отдельный env уже лежит в репозитории: `perf/.env.loadtest`.

Там уже заданы локальные значения для:

- `POSTGRES_PASSWORD`
- `VALKEY_PASSWORD`
- dummy `APP_BOT_TELEGRAM_TOKEN`

Если нужно, их можно поменять перед запуском.

## Быстрый сценарий

Полный цикл для одного режима:

```bash
make perf-reset
make PERF_MODE=valkey perf-up
make PERF_MODE=valkey perf-seed
make PERF_MODE=valkey perf-run
```

Результаты `k6` пишутся в `perf/results/`.
Сводную таблицу по уже готовым summary-файлам можно собрать так:

```bash
make perf-report
```

Отчет будет сохранен в `perf/results/report.md`.
После каждого `perf-run` этот отчет пересобирается автоматически.

## Доступные режимы

- `make perf-reset`
- `make PERF_MODE=valkey perf-up`
- `make PERF_MODE=valkey perf-seed`
- `make PERF_MODE=valkey perf-run`
- `make perf-report`
- `make perf-no-cache`
- `make perf-valkey`
- `make perf-csc`
- `make perf-all`
- `make perf-all-quick`

## Параметры seed

По умолчанию:

- `PERF_CHAT_COUNT=1000`
- `PERF_LINKS_PER_CHAT=100`
- `PERF_CHAT_ID_START=1`

Это дает примерно `100000` ссылок.

## Параметры k6

По умолчанию:

- `PERF_VUS=8`
- `PERF_RAMP_UP=1m`
- `PERF_STAGE_DURATION=5m`
- `PERF_QUICK_RAMP_UP=15s`
- `PERF_QUICK_STAGE_DURATION=90s`
- `PERF_GETS_PER_MUTATION=100`
- `PERF_MUTATION_POOL_SIZE=16`

Пример:

```bash
PERF_VUS=16 PERF_STAGE_DURATION=7m make perf-csc
```

Для быстрой итерации удобно использовать `*-quick` таргеты. Они гоняют тот же сценарий, но с укороченными `ramp-up` и `stage duration`, чтобы быстрее увидеть тренд без полного шестиминутного прогона.

Каждый VU циклически обходит весь диапазон `chat_id`, поэтому кеш сравнивается на более реалистичном доступе, а не на постоянной инвалидации маленького hot set.
