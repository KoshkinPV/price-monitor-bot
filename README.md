# Price & Availability Monitor Bot (Go)

Лёгкий многопоточный сервис мониторинга цен и доступности веб-страниц на **Go** с историей изменений, дедупликацией уведомлений и отправкой алертов в **Telegram**.

Подходит как готовая основа для задач:
- мониторинг цен конкурентов;
- отслеживание наличия товара / вакансий / объявлений;
- проверка доступности сайтов и ключевых слов;
- регулярный сбор данных в фоновом режиме (24/7 в одном Docker-контейнере).

## Особенности
- **Чистая стандартная библиотека Go** — быстрая сборка, минимум памяти, один бинарник без CGO.
- **Worker pool** с ограничением параллелизма и таймаутами на HTTP-запросы.
- **Дедупликация уведомлений (`state.json`)** — атомарная запись состояния; алерты уходят только при реальном изменении цены или доступности.
- **История изменений (`history.jsonl`)** — append-only журнал всех первичных замеров и изменений (удобно анализировать или экспортировать).
- **Dry-run режим** — без `TELEGRAM_BOT_TOKEN` сообщения выводятся в лог, можно проверить работу сразу.
- **Graceful shutdown** по `SIGINT`/`SIGTERM`.

## Быстрый старт

```bash
# Тесты (с проверкой гонок)
go test -race -v ./...

# Разовый запуск в режиме dry-run (вывод в консоль)
go run ./cmd/monitor -config config.example.json -once
```

### С отправкой в Telegram

```bash
export TELEGRAM_BOT_TOKEN="ваш_токен"
export TELEGRAM_CHAT_ID="ваш_chat_id"
go run ./cmd/monitor -config config.example.json
```

### Запуск в Docker

```bash
docker build -t price-monitor-bot .
docker run -d --restart unless-stopped \
  -e TELEGRAM_BOT_TOKEN="ваш_токен" \
  -e TELEGRAM_CHAT_ID="ваш_chat_id" \
  -v $(pwd)/config.example.json:/app/config.json:ro \
  -v $(pwd)/data:/app/data \
  price-monitor-bot
```

## Конфигурация

```json
{
  "interval_seconds": 60,
  "workers": 4,
  "request_timeout_seconds": 10,
  "state_file": "state.json",
  "history_file": "history.jsonl",
  "targets": [
    {
      "name": "Example Product",
      "url": "https://example.com",
      "price_regex": "\\$([0-9]+(?:\\.[0-9]{2})?)",
      "keyword": "Example Domain"
    }
  ]
}
```

## Структура проекта

```
cmd/monitor/main.go          — точка входа, цикл планировщика и graceful shutdown
internal/checker/            — многопоточный HTTP-проверщик (worker pool, regex, keyword)
internal/state/              — атомарное хранилище состояния, дедупликация и JSONL-история
internal/notify/             — клиент Telegram Bot API (с dry-run режимом)
```
