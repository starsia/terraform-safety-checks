# output "instance_hostname" {
#   description = "Private DNS name of the EC2 instance."
#   value       = aws_instance.app_server.private_dns
# }

output "aws_identity" {
    # aws identity to verify terraform plan and apply is done on the right account
    value = data.aws_caller_identity.current.arn
}