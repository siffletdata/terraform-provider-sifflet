# BigQuery source used by the acceptance tests of the provider, in one Sifflet instance. See ../README.md.

terraform {
  required_version = ">= 1.9"

  required_providers {
    google = {
      source  = "hashicorp/google"
      version = "~> 7.0"
    }
    sifflet = {
      source = "siffletdata/sifflet"
    }
  }

  backend "gcs" {}
}

variable "project_id" {
  description = "ID of the GCP project holding the test dataset, set up by the bigquery module."
  type        = string
}

# The Sifflet instance is set with the SIFFLET_HOST and SIFFLET_TOKEN environment variables, as for the tests.
provider "sifflet" {}

provider "google" {
  project = var.project_id
}

locals {
  # Not prefixed by the prefix of the acceptance tests, so that the sweepers keep it.
  name = "tf-provider-tests-bigquery"
}

# One key per Sifflet instance, for the service account of the bigquery module.
resource "google_service_account_key" "sifflet" {
  service_account_id = "projects/${var.project_id}/serviceAccounts/sifflet-tf-provider-tests@${var.project_id}.iam.gserviceaccount.com"
}

resource "sifflet_credentials" "bigquery" {
  name        = local.name
  description = "Read-only access to the BigQuery dataset of the provider acceptance tests."
  value       = base64decode(google_service_account_key.sifflet.private_key)
}

resource "sifflet_source_v2" "bigquery" {
  name = local.name
  # The connection test of BigQuery sources without worker projects fails with an error 500 (BIG-3705). Errors are
  # still reported by the metadata refresh below.
  test_connection = false
  parameters = {
    bigquery = {
      project_id  = var.project_id
      credentials = sifflet_credentials.bigquery.name
    }
  }
}

# Refreshes the catalog of Sifflet when the source is created, and when the tables change.
resource "sifflet_source_v2_metadata_refresh" "bigquery" {
  source_id = sifflet_source_v2.bigquery.id
  triggers = {
    tables = filesha256("${path.module}/../tables.json")
  }
  timeouts = {
    create = "30m"
  }
}
