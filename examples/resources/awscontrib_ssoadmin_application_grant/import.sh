# Use the application ARN and the full AWS grant type, separated by a comma.
app='arn:aws:sso::123456789012:application/ssoins-1234567890abcdef/apl-1234567890abcdef'
terraform import awscontrib_ssoadmin_application_grant.jwt "$app,urn:ietf:params:oauth:grant-type:jwt-bearer"
terraform import awscontrib_ssoadmin_application_grant.code "$app,authorization_code"
terraform import awscontrib_ssoadmin_application_grant.refresh "$app,refresh_token"
terraform import awscontrib_ssoadmin_application_grant.exchange "$app,urn:ietf:params:oauth:grant-type:token-exchange"
