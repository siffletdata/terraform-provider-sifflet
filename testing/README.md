# Acceptance tests fixtures

Some acceptance tests, such as the ones of `sifflet_monitor`, need datasets in the catalog of the Sifflet instance
they run against. These Terraform modules set them up, once: the tests don't create them, and only reference the
tables by URI (`bigquery://<project_id>.sifflet_tf_provider_tests.<table>`).

- `bigquery/` creates a BigQuery dataset with empty tables (defined in `tables.json`), and a read-only service account
  for Sifflet. Apply it once per GCP project, and again when `tables.json` changes.
- `sifflet/` creates a key for this service account, and a BigQuery source in a Sifflet instance, whose metadata is
  refreshed when it's created and when `tables.json` changes. Apply it once per Sifflet instance, and again when
  `tables.json` changes (after the `bigquery` module).

Use a GCP project dedicated to these tests: Sifflet ingests every dataset of the project.

## Setup

Requirements:

- a GCP project, with a bucket for the Terraform states, and credentials allowed to manage BigQuery, service accounts,
  service account keys and custom IAM roles in this project (e.g. `gcloud auth application-default login`). The
  `iam.disableServiceAccountKeyCreation` organization policy must not apply to the project: Sifflet authenticates to
  BigQuery with a service account key.
- for the `sifflet` module, the `SIFFLET_HOST` and `SIFFLET_TOKEN` environment variables of the Sifflet instance, as
  for the tests. Until a release of the provider includes `sifflet_source_v2_metadata_refresh`, use a local build of the
  provider (`go install .`) with a
  [development override](https://developer.hashicorp.com/terraform/cli/config/config-file#development-overrides-for-provider-developers)
  of `siffletdata/sifflet`, e.g. in a dedicated CLI configuration file, used with
  `TF_CLI_CONFIG_FILE=/path/to/this/file`:

  ```hcl
  provider_installation {
    dev_overrides {
      "siffletdata/sifflet" = "/path/to/go/bin" # the output of `go env GOPATH`, followed by /bin
    }
    direct {}
  }
  ```

  Keep `source = "siffletdata/sifflet"` in the module: `terraform init` still looks the provider up in its registry
  (and downloads the published version, unused), which fails with addresses such as `hashicorp.com/edu/sifflet`.

In both `bigquery/` and `sifflet/`, copy `terraform.tfvars.example` to `terraform.tfvars` and `backend.hcl.example` to
`backend.hcl`, and fill them in. In `sifflet/backend.hcl`, use one prefix per Sifflet instance. Then:

```sh
terraform -chdir=testing/bigquery init -backend-config=backend.hcl
terraform -chdir=testing/bigquery apply
terraform -chdir=testing/sifflet init -backend-config=backend.hcl
terraform -chdir=testing/sifflet apply
```

## Running the tests

Set `SIFFLET_TEST_BIGQUERY_PROJECT_ID` to the ID of the GCP project. The tests that need the fixtures are skipped
when it's not set.

The CI of this repository uses the `sifflet-tf-provider-tests` project, and the fixtures are applied by hand: the CI has
no credentials to change them.
