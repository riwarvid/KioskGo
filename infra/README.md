# AWS-infrastruktur

Terraform-konfigurationen beskriver KioskGO:s dev-miljö i `eu-north-1`. Frontend körs via S3 och CloudFront, och API:t körs i ECS med RDS som databas. Konfigurationen innehåller också CodeBuild och ett CloudWatch-larm.

## Resurser

| Fil | Ansvar |
| --- | --- |
| `versions.tf`, `variables.tf` | Terraform- och providerversioner, konto, region och konfiguration |
| `network.tf`, `security.tf` | VPC, två publika och två privata subnät, routning och security groups |
| `database.tf` | Privat RDS PostgreSQL, TLS, backup och Secrets Manager-hemlighet |
| `runtime-foundation.tf` | ECR, CloudWatch Logs och ECS-roller |
| `load-balancer.tf`, `ecs.tf` | Intern ALB, Fargate-tjänst och separat migreringstask på ARM64 |
| `frontend.tf` | Privat S3, CloudFront och VPC origin till ALB |
| `cicd.tf` | Valbar CodeBuild-pipeline, IAM-roll, webhook och tillgänglighetslarm |
| `outputs.tf` | Resursidentifierare och deployment-outputs |
| `tests/` | Terraform-tester med mockad AWS-provider |

API-tasken får publik IP för utgående HTTPS utan NAT Gateway. Inkommande applikationstrafik tillåts från ALB; databastrafik tillåts från API-gruppen. RDS är Single-AZ och saknar publik åtkomst enligt konfigurationen. TLS används för webbläsarens anslutning till CloudFront och för API:ts anslutning till RDS; CloudFront–ALB och ALB–API använder HTTP. En task och Single-AZ ger ingen fullständig zonredundans.

RDS förvaltar administratörens hemlighet i Secrets Manager. Appens lösenord genereras med ephemeral/write-only och injiceras i API-tasken; migreringstasken har en separat execution-roll. State och planer ska behandlas som känsliga.

## Lokal kontroll

Terraform >=1.11 och <2.0 krävs. Exakta providerversioner finns i `.terraform.lock.hcl`.

```sh
make infra-init
make infra-check
```

Kör kommandona från repositoryroten. `terraform test` använder en mockad AWS-provider och skapar inga AWS-resurser.

## Konfiguration och state

Använd `terraform.tfvars.example` som underlag för lokala värden. Lägg inte kontospecifika tfvars, state, planer eller `.terraform/` i Git. Terraform använder lokal state i denna konfiguration; behåll den skyddad och säkerhetskopierad. Ingen fjärrbackend eller statemigrering ingår.

`api_enabled` är `false` som standard. En riktig ARM64-image och en kontrollerad migrering krävs innan API:t aktiveras. `enable_backend_pipeline` är också `false` som standard; den kräver GitHub-repository, branch och en fungerande CodeConnections-anslutning. Cognito är en befintlig resurs och hanteras inte här.

Terraform äger API-taskens mall, men ignorerar ändringar av ECS-tjänstens aktiva task-revision så att pipeline-releaser inte återställs. En ändrad mall, exempelvis ny CORS-konfiguration, måste promoveras separat och samordnas med den aktiva image-digesten. Migreringstasken har separat imageval och ingen automatisk release av schemaändringar.

Kontrollera AWS-identitet, state och aktiv image före en release. Granska Terraform-planen, särskilt ändringar som ersätter eller tar bort RDS, nätverk eller ALB. Sparade planer kan innehålla känslig information.

## Begränsningar

- Det förberedda larmet för `HealthyHostCount` har ingen notifieringsåtgärd.
- ECR-policy behåller de tio senaste bilderna. Kontrollera att önskad rollback-image finns kvar och är kompatibel med databasschemat.
- Backenddeploy kör inte migreringar automatiskt. Backup och schemaändringar hanteras separat.

Se [projektets README](../README.md) för lokal utveckling och övergripande arkitektur.
