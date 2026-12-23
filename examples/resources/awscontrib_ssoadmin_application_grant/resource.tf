variable "application_arn" {
  type = string
}

variable "trusted_token_issuer_arn" {
  type = string
}

# Do not also declare awscontrib_ssoadmin_application_grants for the same ARN.
# Choose the grants the application needs. Each has a separate Terraform address.
resource "awscontrib_ssoadmin_application_grant" "jwt" {
  application_arn = var.application_arn
  jwt_bearer = {
    authorized_token_issuers = [{
      trusted_token_issuer_arn = var.trusted_token_issuer_arn
      authorized_audiences     = ["example-client-id"]
    }]
  }
}

resource "awscontrib_ssoadmin_application_grant" "code" {
  application_arn = var.application_arn
  authorization_code = {
    redirect_uris = ["https://app.example.com/callback"]
  }
}

resource "awscontrib_ssoadmin_application_grant" "refresh" {
  application_arn = var.application_arn
  refresh_token   = true
}

resource "awscontrib_ssoadmin_application_grant" "exchange" {
  application_arn = var.application_arn
  token_exchange  = true
}
