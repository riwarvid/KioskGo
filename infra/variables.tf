variable "aws_account_id" {
  description = "Ditt AWS-kontos 12 siffror. Kontonumret är inte ett lösenord."
  type        = string

  validation {
    condition     = can(regex("^[0-9]{12}$", var.aws_account_id))
    error_message = "aws_account_id måste vara ett kontonummer med exakt 12 siffror."
  }
}

variable "api_image_digest" {
  description = "Publicerad ARM64-bild i projektets ECR, exempelvis sha256:...; null under första uppsättningen."
  type        = string
  default     = null
  validation {
    condition     = var.api_image_digest == null ? true : can(regex("^sha256:[a-f0-9]{64}$", var.api_image_digest))
    error_message = "Ange en fullständig sha256-digest från projektets ECR."
  }
}

variable "api_enabled" {
  description = "Starta en API-task först efter bildpublicering och lyckad migrering."
  type        = bool
  default     = false
}

variable "cognito" {
  description = "Offentlig konfiguration för projektets befintliga Cognito-pool. Poolen ändras inte av Terraform."
  type = object({
    issuer    = string
    client_id = string
    domain    = string
  })
  default = {
    issuer    = "https://cognito-idp.eu-north-1.amazonaws.com/eu-north-1_m6gbYwhSf"
    client_id = "5muh0l2650p1pushff949ifek"
    domain    = "https://eu-north-1m6gbywhsf.auth.eu-north-1.amazoncognito.com"
  }
}

locals {
  region = "eu-north-1"
  name   = "kioskgo-dev"


  public_subnets = {
    a = "10.42.0.0/24"
    b = "10.42.1.0/24"
  }
  private_subnets = {
    a = "10.42.10.0/24"
    b = "10.42.11.0/24"
  }
}


variable "cors_allowed_origins" {
  type    = list(string)
  default = []
  validation {
    condition     = alltrue([for origin in var.cors_allowed_origins : can(regex("^https://[A-Za-z0-9.-]+(:[0-9]+)?$", origin))])
    error_message = "Ange endast HTTPS-origin utan sökväg eller wildcard."
  }
}

variable "enable_backend_pipeline" {
  type    = bool
  default = false
}
variable "github_repository_url" {
  type    = string
  default = ""
  validation {
    condition     = var.github_repository_url == "" || can(regex("^https://github[.]com/[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+([.]git)?$", var.github_repository_url))
    error_message = "Ange en HTTPS-adress till ett GitHub-repository utan credentials."
  }
}
variable "github_branch" {
  type    = string
  default = "main"
  validation {
    condition     = can(regex("^[A-Za-z0-9_-]+$", var.github_branch))
    error_message = "Ange ett enkelt branchnamn utan regex-tecken."
  }
}
variable "github_connection_arn" {
  type    = string
  default = ""
}
