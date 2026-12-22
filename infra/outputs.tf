output "aws_account_id" {
  value = var.aws_account_id
}

output "region" {
  value = local.region
}

output "vpc_id" {
  value = aws_vpc.main.id
}

output "public_subnet_ids" {
  value = [for subnet in aws_subnet.public : subnet.id]
}

output "private_subnet_ids" {
  value = [for subnet in aws_subnet.private : subnet.id]
}

output "security_group_ids" {
  value = {
    alb      = aws_security_group.alb.id
    api      = aws_security_group.api.id
    database = aws_security_group.database.id
  }
}

output "db_subnet_group_name" {
  value = aws_db_subnet_group.main.name
}

output "ecr_repository_url" {
  value = aws_ecr_repository.api.repository_url
}

output "api_log_group_name" {
  value = aws_cloudwatch_log_group.api.name
}

output "execution_role_arn" {
  value = aws_iam_role.execution.arn
}

output "task_role_arn" {
  value = aws_iam_role.task.arn
}

output "website_url" {
  value = "https://${aws_cloudfront_distribution.main.domain_name}"
}

output "api_image_digest" {
  value = var.api_image_digest
}

output "frontend_bucket" {
  value = aws_s3_bucket.frontend.id
}

output "cloudfront_distribution_id" {
  value = aws_cloudfront_distribution.main.id
}

output "deployment" {
  value = {
    cluster           = aws_ecs_cluster.main.name
    service           = aws_ecs_service.api.name
    migration_task    = aws_ecs_task_definition.migrate.arn
    public_subnet_ids = [for subnet in aws_subnet.public : subnet.id]
    security_group_id = aws_security_group.api.id
    database_endpoint = aws_db_instance.main.address
  }
}

output "api_task_template_arn" {
  description = "Terraform-managed API template; coordinate promotion with the release pipeline."
  value       = aws_ecs_task_definition.api.arn
}
