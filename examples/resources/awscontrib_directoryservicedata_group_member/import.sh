# Local member
terraform import awscontrib_directoryservicedata_group_member.rdp_access 'd-1234567890,RDP-Access,operator'

# Alternatively, set member_realm = "corp.example.com" on rdp_access to import a trusted-domain member.
terraform import awscontrib_directoryservicedata_group_member.rdp_access 'd-1234567890,RDP-Access,operator,corp.example.com'
