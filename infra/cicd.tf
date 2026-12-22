
resource "aws_cloudwatch_log_group" "build" {
  count             = var.enable_backend_pipeline ? 1 : 0
  name              = "/codebuild/${local.name}-api"
  retention_in_days = 14
}

resource "aws_iam_role" "codebuild" {
  count = var.enable_backend_pipeline ? 1 : 0
  name  = "${local.name}-codebuild"
  assume_role_policy = jsonencode({
    Version = "2012-10-17"
    Statement = [{ Effect = "Allow", Principal = { Service = "codebuild.amazonaws.com" }, Action = "sts:AssumeRole", Condition = {
      StringEquals = { "aws:SourceAccount" = var.aws_account_id }
      ArnLike      = { "aws:SourceArn" = "arn:aws:codebuild:${local.region}:${var.aws_account_id}:project/${local.name}-api" }
    } }]
  })
}

resource "aws_iam_role_policy" "codebuild" {
  count = var.enable_backend_pipeline ? 1 : 0
  role  = aws_iam_role.codebuild[0].id
  name  = "release-api"
  policy = jsonencode({ Version = "2012-10-17", Statement = [
    { Effect = "Allow", Action = ["ecr:GetAuthorizationToken", "ecs:RegisterTaskDefinition", "ecs:DescribeTaskDefinition"], Resource = "*" },
    { Effect = "Allow", Action = ["ecr:BatchCheckLayerAvailability", "ecr:InitiateLayerUpload", "ecr:UploadLayerPart", "ecr:CompleteLayerUpload", "ecr:PutImage", "ecr:DescribeImages"], Resource = aws_ecr_repository.api.arn },
    { Effect = "Allow", Action = ["ecs:DescribeServices", "ecs:UpdateService"], Resource = aws_ecs_service.api.id, Condition = { ArnEquals = { "ecs:cluster" = aws_ecs_cluster.main.arn } } },
    { Effect = "Allow", Action = ["iam:PassRole"], Resource = [aws_iam_role.execution.arn, aws_iam_role.task.arn], Condition = { StringEquals = { "iam:PassedToService" = "ecs-tasks.amazonaws.com" } } },
    { Effect = "Allow", Action = ["logs:CreateLogStream", "logs:PutLogEvents"], Resource = "${aws_cloudwatch_log_group.build[0].arn}:*" },
    { Effect = "Allow", Action = ["codeconnections:UseConnection", "codeconnections:GetConnection", "codeconnections:GetConnectionToken", "codestar-connections:UseConnection", "codestar-connections:GetConnection", "codestar-connections:GetConnectionToken"], Resource = var.github_connection_arn }
  ] })
}

resource "aws_codebuild_project" "api" {
  count                  = var.enable_backend_pipeline ? 1 : 0
  name                   = "${local.name}-api"
  service_role           = aws_iam_role.codebuild[0].arn
  concurrent_build_limit = 1
  build_timeout          = 60
  queued_timeout         = 60
  artifacts { type = "NO_ARTIFACTS" }
  environment {
    compute_type                = "BUILD_GENERAL1_SMALL"
    image                       = "aws/codebuild/amazonlinux-aarch64-standard:3.0"
    type                        = "ARM_CONTAINER"
    privileged_mode             = true
    image_pull_credentials_type = "CODEBUILD"
    environment_variable {
      name  = "ECR_REPOSITORY_URL"
      value = aws_ecr_repository.api.repository_url
    }
    environment_variable {
      name  = "ECS_CLUSTER"
      value = aws_ecs_cluster.main.name
    }
    environment_variable {
      name  = "ECS_SERVICE"
      value = aws_ecs_service.api.name
    }
    environment_variable {
      name  = "GITHUB_REPOSITORY_URL"
      value = var.github_repository_url
    }
    environment_variable {
      name  = "GITHUB_BRANCH"
      value = var.github_branch
    }
  }
  logs_config {
    cloudwatch_logs {
      group_name = aws_cloudwatch_log_group.build[0].name
    }
  }
  source {
    type            = "GITHUB"
    location        = var.github_repository_url
    git_clone_depth = 0
    buildspec       = "buildspec.yml"
    auth {
      type     = "CODECONNECTIONS"
      resource = var.github_connection_arn
    }
  }
  source_version = "refs/heads/${var.github_branch}"
  lifecycle {
    precondition {
      condition     = var.github_repository_url != "" && var.github_connection_arn != ""
      error_message = "GitHub URL och en färdig CodeConnections-ARN krävs."
    }
  }
  depends_on = [aws_iam_role_policy.codebuild]
}

resource "aws_codebuild_webhook" "api" {
  count        = var.enable_backend_pipeline ? 1 : 0
  project_name = aws_codebuild_project.api[0].name
  build_type   = "BUILD"
  filter_group {
    filter {
      type    = "EVENT"
      pattern = "PUSH"
    }
    filter {
      type    = "HEAD_REF"
      pattern = "^refs/heads/${var.github_branch}$"
    }
  }
}

resource "aws_cloudwatch_metric_alarm" "api_availability" {
  alarm_name          = "${local.name}-no-healthy-targets"
  alarm_description   = "No healthy API targets behind the ALB"
  namespace           = "AWS/ApplicationELB"
  metric_name         = "HealthyHostCount"
  statistic           = "Maximum"
  period              = 60
  evaluation_periods  = 2
  threshold           = 1
  comparison_operator = "LessThanThreshold"
  treat_missing_data  = "breaching"
  dimensions = {
    LoadBalancer = aws_lb.api.arn_suffix
    TargetGroup  = aws_lb_target_group.api.arn_suffix
  }
}
