# Shortcuts. Run `make <target>`, e.g. `make up`.
.PHONY: up down logs reset test test-integration incident psql metrics

DB_URL_HOST = postgres://radar:radar@localhost:5433/radar

up:            ## build and start everything in the background
	docker compose up --build -d

down:          ## stop everything (data is kept)
	docker compose down

reset:         ## stop everything AND delete the database volume (re-runs migrations)
	docker compose down -v

logs:          ## follow logs of all services
	docker compose logs -f

test:          ## Go unit tests (no DB needed)
	cd services/ingestion && go vet ./... && go test ./...

test-integration: ## Go tests including the real-Postgres one (needs `make up`)
	cd services/ingestion && TEST_DATABASE_URL=$(DB_URL_HOST) go test -count=1 ./...

incident:      ## break a service for the demo: make incident SERVICE=payments SECONDS=120
	scripts/inject_fault.sh $(or $(SERVICE),payments) $(or $(SECONDS),120)

psql:          ## open a SQL shell on the database
	docker compose exec db psql -U radar -d radar

metrics:       ## quick look at the latest data via the API
	curl -s 'http://localhost:8080/v1/metrics?limit=5' | python3 -m json.tool
