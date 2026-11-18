terraform {
    required_providers {
      aws = {
        source = "hashicorp/aws"
        version = "~> 6.0"
      }
    }

    required_version = ">= 1.2"

    backend "s3" {
      bucket = "zq-terraform-state-816940506338"
      key    = "state/terraform.tfstate"
      region = "ap-southeast-1"
      use_lockfile = true

    }
}