provider "aws" {
  region = "ap-southeast-1"
}

data "aws_caller_identity" "current" {}

# module "vpc" {
#   source = "terraform-aws-modules/vpc/aws"
#   version = "~> 6.0"

#   name = "example-vpc"
#   cidr = "172.16.0.0/16"

#   azs = [ "ap-southeast-1a", "ap-southeast-1b" ]
#   private_subnets = ["172.16.1.0/24", "172.16.2.0/24"]
#   public_subnets = ["172.16.3.0/24"]

#   enable_dns_hostnames = true

# }

# data "aws_ami" "ubuntu" {
#   most_recent = true

#   filter {
#     name   = "name"
#     values = ["ubuntu/images/hvm-ssd-gp3/ubuntu-noble-24.04-amd64-server-*"]
#   }

#   owners = ["099720109477"] # Canonical
# }


# resource "aws_instance" "app_server" {
#   ami           = data.aws_ami.ubuntu.id
#   instance_type = var.instance_type

#   vpc_security_group_ids = [module.vpc.default_security_group_id]
#   subnet_id              = module.vpc.private_subnets[0]

#   tags = {
#     Name = var.instance_name
#   }
# }