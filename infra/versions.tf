terraform {

  required_version = ">= 1.11.0, < 2.0.0"

  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "~> 6.68.0"
    }
    random = {
      source  = "hashicorp/random"
      version = "~> 3.9.1"
    }
  }


}

provider "aws" {
  region = local.region


  allowed_account_ids = [var.aws_account_id]

  default_tags {
    tags = {
      Project     = "KioskGO"
      Environment = "dev"
      ManagedBy   = "Terraform"
    }
  }
}
