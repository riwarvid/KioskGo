# RDS CA-certifikat

`rds-eu-north-1.pem` är ett offentligt CA-paket för RDS i Stockholm. Paketet hämtades 2026-10-08 från [AWS trust store](https://truststore.pki.rds.amazonaws.com/eu-north-1/eu-north-1-bundle.pem). SHA-256 vid hämtningen: `8d8dc42958c7b9351846609d552b4b38f3b19c92c9d4816b2f814fd148fe18be`.

Docker-bilden placerar paketet under `/app/certs/`. ECS anger `PGSSLROOTCERT` och `PGSSLMODE=verify-full` för verifiering av certifikatkedja och värdnamn. Följ [AWS dokumentation om RDS TLS](https://docs.aws.amazon.com/AmazonRDS/latest/UserGuide/UsingWithRDS.SSL.html) vid certifikatrotation och bygg en ny image vid behov.
