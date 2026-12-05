# Remote state in the bucket created by ../../bootstrap. The bucket name is passed at init:
#   terraform init -backend-config=bucket=<project>-galla-tfstate
# Offline checks use: terraform init -backend=false
terraform {
  backend "gcs" {
    prefix = "galla/demo"
  }
}
