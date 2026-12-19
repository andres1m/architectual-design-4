.PHONY: up seed test test-integration down generate
up:
	docker compose up --build --wait
seed:
	docker compose exec -T db psql -v ON_ERROR_STOP=1 -U trading -d trading < seed.sql
test:
	go test ./...
test-integration:
	go test -tags=integration -count=1 ./...
down:
	docker compose down
generate:
	sqlc generate
