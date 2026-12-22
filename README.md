# KioskGO

KioskGO är ett internt register för kiosker och deras händelsehistorik. Applikationen består av ett REST-API i Go, en React-baserad frontend och en PostgreSQL-databas. Terraform beskriver infrastruktur för drift i AWS.

## Funktioner

- Skapa, visa, söka, filtrera och uppdatera kiosker.
- Arkivera kiosker utan att radera deras data; arkiverade kiosker kan fortfarande visas via en detaljlänk.
- Registrera och läsa kronologisk händelsehistorik med paginering. Händelser ändrar inte kioskens status automatiskt och kan inte redigeras eller raderas via API:et.
- Autentisera användare med Amazon Cognito. Ett separat local-läge finns för utveckling på loopback.

API:t stöder kioskhantering via `/api/kiosks` och händelser via `/api/kiosks/{id}/events`. `/healthz` kontrollerar processen och `/readyz` kontrollerar databasåtkomst och schema. API-specifikationen och utförliga exempel förvaras separat från detta repository.

## Teknik och arkitektur

Backend använder Go 1.26, `net/http`, `pgx` och PostgreSQL. Frontend använder React, TypeScript och Vite; produktionsbygget skapas i `frontend/dist`. Autentisering använder Cognito authorization code med PKCE och access-token.

Terraform-konfigurationen beskriver följande trafikväg:

```text
Webbläsare ── HTTPS ── CloudFront ── S3: frontend
                             └── /api/* ── VPC origin ── intern ALB
                                                            └── ECS Fargate, ARM64
                                                                   └── privat RDS PostgreSQL
```

CloudFront använder HTTPS mot webbläsaren och HTTP till den interna ALB:n. ALB skickar HTTP till API:t; API:ts RDS-anslutning använder TLS med `verify-full`. ECS-tasks ligger i publika subnät med publik IP för utgående HTTPS. RDS och ALB ligger i privata subnät. Den konfigurerade tjänsten har en API-task när den är aktiverad och RDS kör Single-AZ; detta ger inte hög tillgänglighet vid zonfel.

[AWS-infrastrukturen](infra/README.md) använder även ECR, Secrets Manager, IAM-roller och CloudWatch Logs. Terraform innehåller också ett larm för friska ALB-targets. Cognito-poolen är en befintlig resurs och skapas inte av Terraform.

## Säkerhet

Cognito-läget verifierar access-tokens signatur, issuer, giltighet, tokentyp och appklient. Samtliga godkända användare har samma applikationsbehörighet. Health, readiness och offentlig auth-konfiguration är tillgängliga utan token. Local-läget stänger av autentisering och kan bara startas på en loopback-IP.

ECS får databaslösenord via Secrets Manager. API och migrering använder separata execution-roller och olika databasbehörigheter. RDS är konfigurerad utan publik åtkomst och med kryptering samt TLS. CORS tillåter endast konfigurerade origins och ersätter inte autentisering.

## Lokal utveckling

Förutsättningar: Go 1.26, Node.js 24 eller senare med npm, Docker med Compose och Make. Terraform 1.11–1.x behövs för infrastrukturen.

Kopiera exempelkonfigurationen endast vid första uppstarten. Exempeluppgifterna är avsedda för lokal utveckling.

```sh
cp .env.example .env
make db-up
make migrate
make run
```

Starta frontend i en separat terminal:

```sh
make frontend-install
make frontend
```

Frontend finns på `http://127.0.0.1:5173` och API:t på `http://127.0.0.1:8080`. Vite proxar lokala `/api`-anrop till API:t. `DATABASE_URL` används när Go körs direkt; `DOCKER_DATABASE_URL` används av Compose och pekar på databastjänsten i containern. `make db-down` stoppar Compose-resurserna men bevarar databasvolymen.

För Cognito: ange `AUTH_MODE=cognito`, `COGNITO_ISSUER`, `COGNITO_CLIENT_ID` och `COGNITO_DOMAIN` i `.env`. Registrera den använda frontend-origin med avslutande `/` som både callback och logout i Cognito-klienten. Docker-API:t kräver Cognito-konfiguration; efter konfigurering kan det startas med:

```sh
make docker-migrate
make docker-up
```

Migrering körs separat från API-starten. Ändra inte redan tillämpade SQL-migreringar; lägg till en ny version. Schemaändringar har ingen automatisk rollback.

## Testning

```sh
make test             # Go-tester utan integrationstagg
make check            # go vet
make frontend-build   # TypeScript-kontroll och Vite-bygge
make infra-check      # Terraform-format, validering och mockade tester
```

`make test-integration` kräver en isolerad lokal PostgreSQL-instans och behörighet att skapa och ta bort testdatabaser. Testerna kör migreringar och får inte riktas mot produktionsdata. Det separata rollprovet kräver dessutom ett isolerat PostgreSQL-kluster eftersom roller delas inom klustret.

Playwright-proven körs med `make frontend-test` efter installation av en Playwright-webbläsare. CRUD-proven kräver lokalt API och databas och skapar testdata som arkiveras. Auth-proven använder en simulerad identitetsleverantör.

## CI/CD och drift

Frontend och API körs i AWS via S3/CloudFront och ECS Fargate. Frontenden kan också byggas med Amplify enligt `amplify.yml`.

`buildspec.yml` och `scripts/codebuild_release.py` innehåller en releasekedja från GitHub via CodeBuild och ECR till ECS. Pipelinen använder image-digests och rullande utrullning, och kör inte databasmigreringar automatiskt.

För Amplify sätts `AMPLIFY_MONOREPO_APP_ROOT=frontend` och `VITE_API_BASE_URL` till API:ts CloudFront-adress. Frontendens origin behöver också läggas till i `cors_allowed_origins` och bland Cognitos callback- och logoutadresser.

Terraform hanterar task-mallen medan releasepipelinen uppdaterar ECS-tjänstens aktiva revision. Ändringar i mallen, exempelvis CORS, behöver därför samordnas med den aktiva imagen. Migrering och återgång hanteras separat.

## Projektstruktur

```text
backend/              Go-API, databaslager, migreringar och Dockerfile
frontend/             React-gränssnitt, Vite-konfiguration och Playwright-tester
infra/                Terraform-konfiguration och mockade infrastrukturtester
scripts/              Manuella AWS-kommandon och backendens releaseprogram
compose.yaml          Lokal PostgreSQL, API och separat migreringstjänst
Makefile              Utvecklings-, bygg- och testkommandon
amplify.yml           Byggkonfiguration för Amplify Hosting
buildspec.yml         Bygg- och releasekonfiguration för CodeBuild
```
