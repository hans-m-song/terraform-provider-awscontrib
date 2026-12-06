variable "initial_connect_password" {
  type      = string
  sensitive = true
  ephemeral = true
}

# This example uses a Connect-managed identity and Terraform 1.11 or later.
resource "awscontrib_connect_user" "example" {
  instance_id          = "aaaaaaaa-bbbb-cccc-dddd-111111111111"
  username             = "support-agent"
  adopt_existing       = true
  routing_profile_id   = "aaaaaaaa-bbbb-cccc-dddd-222222222222"
  security_profile_ids = ["aaaaaaaa-bbbb-cccc-dddd-333333333333"]
  password_wo          = var.initial_connect_password

  identity_info = {
    email      = "support-agent@example.com"
    first_name = "Support"
    last_name  = "Agent"
  }

  phone_config = {
    phone_type = "SOFT_PHONE"
  }
}

# Adopt a user that already exists and leave its settings managed in Connect.
resource "awscontrib_connect_user" "existing" {
  instance_id    = "aaaaaaaa-bbbb-cccc-dddd-111111111111"
  username       = "existing-agent"
  adopt_existing = true
}
