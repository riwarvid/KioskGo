
mock_provider "aws" {
  mock_resource "aws_iam_role" {
    defaults = { arn = "arn:aws:iam::123456789012:role/mock-role" }
  }
  mock_resource "aws_lb" {
    defaults = {
      arn      = "arn:aws:elasticloadbalancing:eu-north-1:123456789012:loadbalancer/app/mock/1234567890123456"
      dns_name = "internal-mock.eu-north-1.elb.amazonaws.com"
    }
  }
  mock_resource "aws_lb_target_group" {
    defaults = { arn = "arn:aws:elasticloadbalancing:eu-north-1:123456789012:targetgroup/mock/1234567890123456" }
  }
  mock_resource "aws_ecs_cluster" {
    defaults = { id = "arn:aws:ecs:eu-north-1:123456789012:cluster/mock" }
  }
  mock_resource "aws_ecs_task_definition" {
    defaults = { arn = "arn:aws:ecs:eu-north-1:123456789012:task-definition/mock:1" }
  }
  mock_resource "aws_ecr_repository" {
    defaults = {
      arn            = "arn:aws:ecr:eu-north-1:123456789012:repository/mock"
      repository_url = "123456789012.dkr.ecr.eu-north-1.amazonaws.com/mock"
    }
  }
  mock_resource "aws_secretsmanager_secret" {
    defaults = { arn = "arn:aws:secretsmanager:eu-north-1:123456789012:secret:mock-application-AbCdEf" }
  }
  mock_resource "aws_db_instance" {
    defaults = {
      address = "database.example.test"
      master_user_secret = [{
        secret_arn    = "arn:aws:secretsmanager:eu-north-1:123456789012:secret:mock-admin-AbCdEf"
        kms_key_id    = "arn:aws:kms:eu-north-1:123456789012:key/12345678-1234-1234-1234-123456789012"
        secret_status = "active"
      }]
    }
  }
}

variables {
  aws_account_id = "123456789012"

  api_enabled      = false
  api_image_digest = null
}

run "isolated_network_and_least_privilege" {
  command = apply

  assert {
    condition = (
      length(aws_subnet.public) == 2 && length(aws_subnet.private) == 2 &&
      alltrue([for subnet in aws_subnet.private : !subnet.map_public_ip_on_launch]) &&
      length(aws_route_table.private.route) == 0 &&
      alltrue([for association in aws_route_table_association.private : association.route_table_id == aws_route_table.private.id]) &&
      toset(aws_db_subnet_group.main.subnet_ids) == toset([for subnet in aws_subnet.private : subnet.id])
    )
    error_message = "RDS ska bara använda privata subnät utan internetroute eller automatisk publik IP."
  }

  assert {
    condition = (
      aws_route.internet.route_table_id == aws_route_table.public.id &&
      aws_route.internet.gateway_id == aws_internet_gateway.main.id &&
      aws_route.internet.destination_cidr_block == "0.0.0.0/0" &&
      alltrue([for association in aws_route_table_association.public : association.route_table_id == aws_route_table.public.id])
    )
    error_message = "Endast publika subnät ska använda internetgatewayn för taskens utgående trafik."
  }

  assert {
    condition = (
      aws_vpc_security_group_ingress_rule.api_from_alb.referenced_security_group_id == aws_security_group.alb.id &&
      aws_vpc_security_group_ingress_rule.api_from_alb.security_group_id == aws_security_group.api.id &&
      aws_vpc_security_group_ingress_rule.api_from_alb.from_port == 8080 &&
      aws_vpc_security_group_ingress_rule.api_from_alb.to_port == 8080 &&
      aws_vpc_security_group_ingress_rule.api_from_alb.cidr_ipv4 == null &&
      aws_vpc_security_group_ingress_rule.database_from_api.referenced_security_group_id == aws_security_group.api.id &&
      aws_vpc_security_group_ingress_rule.database_from_api.security_group_id == aws_security_group.database.id &&
      aws_vpc_security_group_ingress_rule.database_from_api.from_port == 5432 &&
      aws_vpc_security_group_ingress_rule.database_from_api.to_port == 5432 &&
      aws_vpc_security_group_ingress_rule.database_from_api.cidr_ipv4 == null &&
      length(aws_default_security_group.main.ingress) == 0 &&
      length(aws_default_security_group.main.egress) == 0
    )
    error_message = "API och databas ska använda gruppreferenser på rätt port; default-gruppen ska vara stängd."
  }

  assert {
    condition = (
      aws_vpc_security_group_egress_rule.alb_to_api.referenced_security_group_id == aws_security_group.api.id &&
      aws_vpc_security_group_egress_rule.alb_to_api.from_port == 8080 &&
      aws_vpc_security_group_egress_rule.api_to_database.referenced_security_group_id == aws_security_group.database.id &&
      aws_vpc_security_group_egress_rule.api_to_database.from_port == 5432 &&
      aws_vpc_security_group_egress_rule.api_https.from_port == 443 &&
      aws_vpc_security_group_egress_rule.api_https.to_port == 443 &&
      aws_vpc_security_group_egress_rule.api_https.ip_protocol == "tcp"
    )
    error_message = "Utgående regler ska bara ge ALB→API, API→PostgreSQL och API→HTTPS."
  }

  assert {
    condition = (
      jsondecode(aws_iam_role.execution.assume_role_policy).Statement[0].Condition.StringEquals["aws:SourceAccount"] == var.aws_account_id &&
      jsondecode(aws_iam_role.task.assume_role_policy).Statement[0].Condition.StringEquals["aws:SourceAccount"] == var.aws_account_id &&
      jsondecode(aws_iam_role_policy.execution.policy).Statement[1].Resource == aws_ecr_repository.api.arn &&
      jsondecode(aws_iam_role_policy.execution.policy).Statement[2].Resource == "${aws_cloudwatch_log_group.api.arn}:*" &&
      !contains(flatten([for statement in jsondecode(aws_iam_role_policy.execution.policy).Statement : statement.Action]), "ecr:PutImage")
    )
    error_message = "ECS-rollerna ska avgränsas till kontot; execution-rollen ska bara läsa egna bilder och skriva egna loggar."
  }

  assert {
    condition = (
      aws_ecr_repository.api.image_tag_mutability == "IMMUTABLE" &&
      !aws_ecr_repository.api.force_delete &&
      jsondecode(aws_ecr_lifecycle_policy.api.policy).rules[0].selection.countNumber == 10 &&
      aws_cloudwatch_log_group.api.retention_in_days == 14
    )
    error_message = "Bilder ska ha beständiga versionstaggar, skydd mot tvångsradering och begränsad lagring/loggretention."
  }

  assert {
    condition = (
      !aws_db_instance.main.publicly_accessible && aws_db_instance.main.storage_encrypted &&
      aws_db_instance.main.backup_retention_period == 1 && aws_db_instance.main.deletion_protection &&
      !aws_db_instance.main.skip_final_snapshot && aws_db_instance.main.manage_master_user_password &&
      aws_db_instance.main.password == null &&
      aws_secretsmanager_secret_version.application.secret_string == null &&
      aws_secretsmanager_secret_version.application.secret_string_wo == null &&
      aws_ecs_service.api.desired_count == 0
    )
    error_message = "RDS ska vara privat, krypterad och ha backup; lösenord ska vara utanför state och API:t ska börja avstängt."
  }

  assert {
    condition = (
      jsondecode(aws_iam_role_policy.execution.policy).Statement[3].Resource == aws_secretsmanager_secret.application.arn &&
      !strcontains(aws_iam_role_policy.execution.policy, aws_db_instance.main.master_user_secret[0].secret_arn) &&
      contains(jsondecode(aws_iam_role_policy.migration_execution.policy).Statement[3].Resource, aws_db_instance.main.master_user_secret[0].secret_arn) &&
      jsondecode(aws_ecs_task_definition.api.container_definitions)[0].readonlyRootFilesystem &&
      jsondecode(aws_ecs_task_definition.api.container_definitions)[0].user == "65532:65532" &&
      aws_ecs_task_definition.api.runtime_platform[0].cpu_architecture == "ARM64"
    )
    error_message = "API:t ska köra utan root på ARM64 och får inte läsa administratörshemligheten."
  }

  assert {
    condition = (
      aws_lb.api.internal &&
      aws_vpc_security_group_ingress_rule.alb_from_cloudfront.referenced_security_group_id == data.aws_security_group.cloudfront.id &&
      aws_s3_bucket_public_access_block.frontend.block_public_policy &&
      aws_s3_bucket_public_access_block.frontend.restrict_public_buckets &&
      aws_cloudfront_distribution.main.ordered_cache_behavior[0].cache_policy_id == data.aws_cloudfront_cache_policy.disabled.id &&
      aws_cloudfront_distribution.main.ordered_cache_behavior[0].origin_request_policy_id == data.aws_cloudfront_origin_request_policy.api.id &&
      alltrue([for response in aws_cloudfront_distribution.main.custom_error_response : response.error_caching_min_ttl == 0 && contains([null, ""], response.response_page_path)]) &&
      jsondecode(aws_s3_bucket_policy.frontend.policy).Statement[0].Condition.StringEquals["AWS:SourceArn"] == aws_cloudfront_distribution.main.arn
    )
    error_message = "CloudFront ska vara vägen in, S3 ska vara privat och API-svar får inte cachas eller ersättas med HTML."
  }
}

run "release_uses_exact_image_and_one_task" {
  command = apply
  variables {
    api_enabled      = true
    api_image_digest = "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
  }
  assert {
    condition = (
      aws_ecs_service.api.desired_count == 1 &&
      endswith(jsondecode(aws_ecs_task_definition.api.container_definitions)[0].image, "@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa") &&
      jsondecode(aws_ecs_task_definition.migrate.container_definitions)[0].image == jsondecode(aws_ecs_task_definition.api.container_definitions)[0].image
    )
    error_message = "Release ska starta en task och använda exakt samma bild för API och migrering."
  }
}

run "reject_start_without_published_image" {
  command = plan
  variables {
    api_enabled      = true
    api_image_digest = null
  }
  expect_failures = [aws_ecs_service.api]
}

run "reject_invalid_account_id" {
  command = plan
  variables {
    aws_account_id = "fel-konto"
  }
  expect_failures = [var.aws_account_id]
}

run "pipeline_is_scoped_and_serialized" {
  command = apply
  variables {
    enable_backend_pipeline = true
    github_repository_url   = "https://github.com/example/kioskgo"
    github_branch           = "main"
    github_connection_arn   = "arn:aws:codeconnections:eu-north-1:123456789012:connection/12345678-1234-1234-1234-123456789012"
  }
  assert {
    condition     = aws_codebuild_project.api[0].concurrent_build_limit == 1 && aws_codebuild_project.api[0].environment[0].type == "ARM_CONTAINER"
    error_message = "Pipeline måste vara serialiserad och bygga för ARM."
  }
  assert {
    condition     = aws_cloudwatch_metric_alarm.api_availability.metric_name == "HealthyHostCount" && aws_cloudwatch_metric_alarm.api_availability.treat_missing_data == "breaching"
    error_message = "Ett tillgänglighetslarm för target group måste finnas."
  }
}
