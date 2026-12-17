# BigQuery dataset used by the acceptance tests of the provider, with a read-only service account for Sifflet.
# See ../README.md.

terraform {
  required_version = ">= 1.9"

  required_providers {
    google = {
      source  = "hashicorp/google"
      version = "~> 7.0"
    }
  }

  backend "gcs" {}
}

variable "project_id" {
  description = "ID of the GCP project holding the test dataset. Use a project dedicated to these tests: Sifflet ingests every dataset of the project."
  type        = string
}

variable "location" {
  description = "Location of the BigQuery dataset."
  type        = string
  default     = "EU"
}

provider "google" {
  project = var.project_id
}

locals {
  # The tables are shared with the sifflet module, which refreshes the catalog of Sifflet when they change.
  tables = jsondecode(file("${path.module}/../tables.json"))
}

resource "google_project_service" "bigquery" {
  service            = "bigquery.googleapis.com"
  disable_on_destroy = false
}

resource "google_bigquery_dataset" "tests" {
  dataset_id                 = "sifflet_tf_provider_tests"
  location                   = var.location
  description                = "Tables used by the acceptance tests of the Sifflet Terraform provider. The tables are empty: the tests only need them in the catalog of Sifflet."
  delete_contents_on_destroy = true

  depends_on = [google_project_service.bigquery]
}

resource "google_bigquery_table" "tests" {
  for_each = local.tables

  dataset_id          = google_bigquery_dataset.tests.dataset_id
  table_id            = each.key
  description         = each.value.description
  schema              = jsonencode(each.value.schema)
  deletion_protection = false

  dynamic "time_partitioning" {
    for_each = each.value.time_partitioning_field == null ? [] : [each.value.time_partitioning_field]
    content {
      type  = "DAY"
      field = time_partitioning.value
    }
  }
}

# Service account used by Sifflet, with the permissions listed in https://docs.siffletdata.com/docs/bigquery.
# Its keys are created by the sifflet module, one per Sifflet instance.
resource "google_service_account" "sifflet" {
  account_id   = "sifflet-tf-provider-tests"
  display_name = "Sifflet (Terraform provider acceptance tests)"
}

resource "google_project_iam_custom_role" "sifflet" {
  role_id = "siffletTfProviderTests"
  title   = "Sifflet (Terraform provider acceptance tests)"
  permissions = [
    "bigquery.datasets.get",
    "bigquery.jobs.create",
    "bigquery.jobs.listAll",
    "bigquery.tables.get",
    "bigquery.tables.getData",
    "bigquery.tables.list",
  ]
}

resource "google_project_iam_member" "sifflet" {
  project = var.project_id
  role    = google_project_iam_custom_role.sifflet.id
  member  = google_service_account.sifflet.member
}

output "service_account_email" {
  value = google_service_account.sifflet.email
}
