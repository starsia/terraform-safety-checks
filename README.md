# Quick terraform crash course 

Reference: https://developer.hashicorp.com/terraform/tutorials/aws-get-started/install-cli

login with `aws login`

extract terraform plan with `terraform plan -out=plan.bin`

output to json with `terraform show -json plan.bin | ConvertFrom-Json | Select-Object -ExpandProperty resource_changes | Select-Object -First 1 | ConvertTo-Json -Depth 10`