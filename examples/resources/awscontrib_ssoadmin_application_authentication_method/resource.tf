variable "application_arn" {
  type = string
}

variable "actor_role_arn" {
  type = string
}

resource "awscontrib_ssoadmin_application_authentication_method" "iam" {
  application_arn = var.application_arn
  iam = {
    actor_policy = jsonencode({
      Version = "2012-10-17"
      Statement = [{
        Effect    = "Allow"
        Principal = { AWS = var.actor_role_arn }
        Action    = "sso-oauth:CreateTokenWithIAM"
        Resource  = "*"
      }]
    })
  }
}
