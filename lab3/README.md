# Торги · UC-06

Сервис принимает онлайн-ставку и возвращает результат после фиксации транзакции PostgreSQL. [Отчёт](LAB_3_REPORT.md) содержит диаграммы и разбор принципов проектирования.

## Запуск

В каталоге `lab3` нужны Docker с Compose, Make и curl. Для запуска через Compose локальная установка Go не требуется.

```bash
make up
make seed
curl -i http://127.0.0.1:8080/health
```

API при старте применяет миграции goose. Переменные для локальной настройки указаны в [.env.example](.env.example). Если порт занят, скопируйте файл в `.env`, поменяйте HTTP_PORT и используйте тот же порт в curl. Порт БД наружу не публикуется.

## Демонстрация

На новой базе у открытого лота цена 1000 ₽. Все суммы в API указаны в копейках. Заголовок X-User-ID имитирует уже проверенную личность. Клиент может указать любой UUID, поэтому этот режим предназначен только для локального стенда.

```bash
base=http://127.0.0.1:8080/api/v1
prefix=00000000-0000-4000-8000-00000000000
auction=${prefix}1
lot=${prefix}2
user=${prefix}4
url="$base/auctions/$auction/lots/$lot/bids"

curl -i "$url" -H "X-User-ID: $user" -H 'Content-Type: application/json' \
  -d '{"amount":150000}'
```

Первая ставка в 1500 ₽ возвращает `201 Created` с полями `bid_id`, `lot_id`, `amount` и `created_at` в UTC. Повторите команду с той же суммой, чтобы увидеть `409 Conflict`.

```json
{"code":"bid_too_low","message":"Ставка должна превышать текущую цену","current_price":150000}
```

Два участника одновременно предлагают по 2000 ₽. В той же оболочке выполните следующий блок один раз после ставки в 1500 ₽.

```bash
for bidder in "${prefix}4" "${prefix}5"; do
  curl -sS -w 'HTTP %{http_code}\n' "$url" -H "X-User-ID: $bidder" \
    -H 'Content-Type: application/json' -d '{"amount":200000}' &
done
wait
```

Ожидаются один ответ 201 и один 409. В журнале будут две принятые ставки с учётом первой в 1500 ₽.

```bash
docker compose exec db psql -U trading -d trading -c \
  'SELECT seq, bidder_id, amount, created_at FROM auction_events e
   JOIN bids b ON b.auction_id=e.auction_id AND b.id=e.bid_id ORDER BY seq'
```

### Контракт POST /api/v1/auctions/{auction_id}/lots/{lot_id}/bids

Тело запроса ограничено 1024 байтами. При ошибке сервер возвращает JSON с полями `code` и `message`.

| HTTP | code | Как воспроизвести |
|---|---|---|
| 400 | invalid_request, invalid_id | Пропустить amount, добавить неизвестное поле или передать некорректный UUID |
| 401 | unauthorized | Убрать X-User-ID |
| 403 | not_participant | Передать пользователя с окончанием 6 |
| 404 | auction_not_found | Указать аукцион с окончанием 7 |
| 409 | lot_not_active | Указать закрытый лот с окончанием 3 |
| 409 | bid_too_low | Повторить предыдущую ставку, в ответе придёт current_price |
| 422 | invalid_amount | Передать 0 или отрицательную сумму |
| 500 | internal_error | Внутренний сбой, подробности остаются в логах сервера |

`make down` останавливает стенд. Данные в томе сохраняются, повторный `make seed` оставляет прежние цены.

## Разработка

Для локальных тестов нужен Go 1.26 или новее. Интеграционные тесты создают отдельный PostgreSQL 18 через Testcontainers, для них нужен доступ к Docker. Запускать стенд перед тестами не требуется.

```bash
make test
make test-integration
go test -race -tags=integration -count=1 ./...
go vet -tags=integration ./...
```

SQL лежит в [queries](internal/adapter/postgres/queries/trading.sql), схема в [migrations](migrations/001_trading.sql). После правок выполните `make generate` с sqlc (использована версия 1.31.1). Сгенерированный пакет включён в репозиторий. Для обновления PNG запустите PlantUML из lab3 командой `java -jar /путь/к/plantuml.jar docs/*/*.puml` (использована версия 1.2025.10).
