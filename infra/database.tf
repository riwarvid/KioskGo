
resource "aws_db_instance" "main" {
  identifier                  = local.name
  engine                      = "postgres"
  engine_version              = "17.11"
  instance_class              = "db.t4g.micro"
  db_name                     = "kioskgo"
  username                    = "kioskgo_admin"
  manage_master_user_password = true
  allocated_storage           = 20
  max_allocated_storage       = 0
  storage_type                = "gp3"
  storage_encrypted           = true
  multi_az                    = false
  availability_zone           = "${local.region}b"
  publicly_accessible         = false
  db_subnet_group_name        = aws_db_subnet_group.main.name
  vpc_security_group_ids      = [aws_security_group.database.id]
  parameter_group_name        = aws_db_parameter_group.main.name
  ca_cert_identifier          = "rds-ca-rsa2048-g1"

  backup_retention_period     = 1
  backup_window               = "02:00-03:00"
  maintenance_window          = "sun:03:00-sun:04:00"
  auto_minor_version_upgrade  = true
  allow_major_version_upgrade = false
  deletion_protection         = true
  skip_final_snapshot         = false
  final_snapshot_identifier   = "${local.name}-final"
  copy_tags_to_snapshot       = true

  engine_lifecycle_support = "open-source-rds-extended-support-disabled"
}

resource "aws_db_parameter_group" "main" {
  name   = "${local.name}-postgres17"
  family = "postgres17"

  parameter {
    name  = "rds.force_ssl"
    value = "1"

    apply_method = "pending-reboot"
  }
}


ephemeral "random_password" "application" {
  length  = 48
  special = false
}

resource "aws_secretsmanager_secret" "application" {
  name                    = "${local.name}/database-application"
  description             = "Credentials for the limited kioskgo_app PostgreSQL role"
  recovery_window_in_days = 7
}

resource "aws_secretsmanager_secret_version" "application" {
  secret_id = aws_secretsmanager_secret.application.id
  secret_string_wo = jsonencode({
    username = "kioskgo_app"
    password = ephemeral.random_password.application.result
  })

  secret_string_wo_version = 1

}
