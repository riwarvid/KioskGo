resource "aws_ecs_cluster" "main" {
  name = local.name
  setting {

    name  = "containerInsights"
    value = "disabled"
  }
}

locals {

  api_image = var.api_image_digest == null ? "${aws_ecr_repository.api.repository_url}:bootstrap" : "${aws_ecr_repository.api.repository_url}@${var.api_image_digest}"
  database_environment = [
    { name = "PGHOST", value = aws_db_instance.main.address },
    { name = "PGPORT", value = "5432" },
    { name = "PGDATABASE", value = "kioskgo" },
    { name = "PGSSLMODE", value = "verify-full" },
    { name = "PGSSLROOTCERT", value = "/app/certs/rds-eu-north-1.pem" },
  ]
  log_configuration = {
    logDriver = "awslogs"
    options = {
      awslogs-group         = aws_cloudwatch_log_group.api.name
      awslogs-region        = local.region
      awslogs-stream-prefix = "ecs"
    }
  }
}

resource "aws_ecs_task_definition" "api" {
  family                   = "${local.name}-api"
  skip_destroy             = true
  requires_compatibilities = ["FARGATE"]
  network_mode             = "awsvpc"
  cpu                      = "256"
  memory                   = "512"
  execution_role_arn       = aws_iam_role.execution.arn
  task_role_arn            = aws_iam_role.task.arn

  runtime_platform {
    operating_system_family = "LINUX"
    cpu_architecture        = "ARM64"
  }

  container_definitions = jsonencode([{
    name                   = "api"
    image                  = local.api_image
    essential              = true
    user                   = "65532:65532"
    readonlyRootFilesystem = true
    stopTimeout            = 30

    portMappings   = [{ containerPort = 8080, hostPort = 8080, protocol = "tcp" }]
    mountPoints    = []
    volumesFrom    = []
    systemControls = []
    environment = concat(local.database_environment, [
      { name = "PGUSER", value = "kioskgo_app" },
      { name = "HTTP_ADDR", value = "0.0.0.0:8080" },
      { name = "AUTH_MODE", value = "cognito" },
      { name = "CORS_ALLOWED_ORIGINS", value = join(",", var.cors_allowed_origins) },
      { name = "COGNITO_ISSUER", value = var.cognito.issuer },
      { name = "COGNITO_CLIENT_ID", value = var.cognito.client_id },
      { name = "COGNITO_DOMAIN", value = var.cognito.domain },
    ])
    secrets          = [{ name = "PGPASSWORD", valueFrom = "${aws_secretsmanager_secret.application.arn}:password::" }]
    logConfiguration = local.log_configuration
    linuxParameters  = { capabilities = { add = [], drop = ["ALL"] } }
    healthCheck = {
      command     = ["CMD-SHELL", "wget -q -O /dev/null http://127.0.0.1:8080/readyz || exit 1"]
      interval    = 30
      timeout     = 5
      retries     = 3
      startPeriod = 30
    }
  }])

  depends_on = [aws_iam_role_policy.execution, aws_secretsmanager_secret_version.application]
}


resource "aws_ecs_task_definition" "migrate" {
  family                   = "${local.name}-migrate"
  requires_compatibilities = ["FARGATE"]
  network_mode             = "awsvpc"
  cpu                      = "256"
  memory                   = "512"
  execution_role_arn       = aws_iam_role.migration_execution.arn
  task_role_arn            = aws_iam_role.task.arn

  runtime_platform {
    operating_system_family = "LINUX"
    cpu_architecture        = "ARM64"
  }

  container_definitions = jsonencode([{
    name                   = "migrate"
    image                  = local.api_image
    entryPoint             = ["/app/migrate"]
    essential              = true
    user                   = "65532:65532"
    readonlyRootFilesystem = true
    environment            = local.database_environment
    portMappings           = []
    mountPoints            = []
    volumesFrom            = []
    systemControls         = []
    secrets = [
      { name = "PGUSER", valueFrom = "${aws_db_instance.main.master_user_secret[0].secret_arn}:username::" },
      { name = "PGPASSWORD", valueFrom = "${aws_db_instance.main.master_user_secret[0].secret_arn}:password::" },
      { name = "APP_DB_PASSWORD", valueFrom = "${aws_secretsmanager_secret.application.arn}:password::" },
    ]
    logConfiguration = local.log_configuration
    linuxParameters  = { capabilities = { add = [], drop = ["ALL"] } }
  }])

  depends_on = [aws_iam_role_policy.migration_execution, aws_secretsmanager_secret_version.application]
}

resource "aws_ecs_service" "api" {
  name                               = "api"
  cluster                            = aws_ecs_cluster.main.id
  task_definition                    = aws_ecs_task_definition.api.arn
  launch_type                        = "FARGATE"
  platform_version                   = "1.4.0"
  desired_count                      = var.api_enabled ? 1 : 0
  health_check_grace_period_seconds  = 60
  deployment_minimum_healthy_percent = 100
  deployment_maximum_percent         = 200
  enable_ecs_managed_tags            = true
  propagate_tags                     = "SERVICE"

  deployment_circuit_breaker {
    enable   = true
    rollback = true
  }

  network_configuration {
    subnets          = [for subnet in aws_subnet.public : subnet.id]
    security_groups  = [aws_security_group.api.id]
    assign_public_ip = true
  }

  load_balancer {
    target_group_arn = aws_lb_target_group.api.arn
    container_name   = "api"
    container_port   = 8080
  }


  lifecycle {
    ignore_changes = [task_definition]
    precondition {
      condition     = !var.api_enabled || var.api_image_digest != null
      error_message = "Publicera en bild, ange api_image_digest och kör migrering innan API:t aktiveras."
    }
  }

  depends_on = [aws_lb_listener.api, aws_route.internet, aws_route_table_association.public]
}
