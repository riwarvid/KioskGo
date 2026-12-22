-include .env
export DATABASE_URL HTTP_ADDR AUTH_MODE COGNITO_ISSUER COGNITO_CLIENT_ID COGNITO_DOMAIN

.PHONY: db-up db-down migrate run test test-integration check frontend-install frontend frontend-build frontend-test docker-build docker-migrate docker-up docker-down docker-logs infra-init infra-check infra-plan

db-up:
	docker compose up -d --wait db

db-down:
	docker compose down

migrate:
	cd backend && go run ./cmd/migrate

run:
	cd backend && go run ./cmd/api

test:
	cd backend && go test ./...

test-integration: export TEST_DATABASE_URL = $(DATABASE_URL)
test-integration:
	cd backend && go test -tags=integration -count=1 ./internal/httpapi

check:
	cd backend && go vet ./...

frontend-install:
	cd frontend && npm ci

frontend:
	cd frontend && npm run dev

frontend-build:
	cd frontend && npm run build

frontend-test:
	cd frontend && npm run test:e2e

docker-build:
	docker compose build api

docker-migrate: db-up
	docker compose run --rm --build migrate

docker-up:
	docker compose up -d --build --wait api

docker-down:
	docker compose down

docker-logs:
	docker compose logs -f api

infra-init:
	terraform -chdir=infra init -input=false

infra-check:
	terraform -chdir=infra fmt -check -recursive
	terraform -chdir=infra validate
	terraform -chdir=infra test

infra-plan:
	umask 077 && terraform -chdir=infra plan -input=false -out=deployment.tfplan
