resource "awscontrib_directoryservicedata_group_member" "rdp_access" {
  directory_id = aws_directoryservicedata_group.rdp.directory_id
  group_name   = aws_directoryservicedata_group.rdp.sam_account_name
  member_name  = aws_directoryservicedata_user.operator.sam_account_name
}
