variable "application_arn" {
  type = string
}

variable "trusted_token_issuer_arn" {
  type = string
}

# This resource owns every grant on the application.
# Do not also declare singular grants for the same ARN.
resource "awscontrib_ssoadmin_application_grants" "this" {
  application_arn = var.application_arn

  authorization_code = {
    redirect_uris = ["https://app.example.com/callback"]
  }

  jwt_bearer = {
    authorized_token_issuers = [{
      trusted_token_issuer_arn = var.trusted_token_issuer_arn
      authorized_audiences     = ["example-client-id"]
    }]
  }

  refresh_token  = true
  token_exchange = false
}
