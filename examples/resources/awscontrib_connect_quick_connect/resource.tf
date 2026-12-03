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

resource "awscontrib_connect_quick_connect" "example" {
  instance_id    = awscontrib_connect_user.example.instance_id
  name           = "Support agent"
  type           = "USER"
  adopt_existing = true

  config = {
    user_id         = awscontrib_connect_user.example.user_id
    contact_flow_id = "aaaaaaaa-bbbb-cccc-dddd-444444444444"
  }
}

resource "awscontrib_connect_queue_quick_connect_associations" "example" {
  instance_id       = awscontrib_connect_quick_connect.example.instance_id
  queue_id          = "aaaaaaaa-bbbb-cccc-dddd-555555555555"
  quick_connect_ids = [awscontrib_connect_quick_connect.example.quick_connect_id]
}
