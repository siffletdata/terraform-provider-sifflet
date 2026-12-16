# Wait for the first metadata refresh of a source before creating resources that
# depend on its assets.
resource "sifflet_source_v2_metadata_refresh" "example" {
  source_id = sifflet_source_v2.example.id
}

# Make sure the source had a successful metadata refresh in the last 24 hours:
# when that's not the case, `terraform apply` triggers a new metadata refresh and
# waits for it (for up to 2 hours).
resource "sifflet_source_v2_metadata_refresh" "daily" {
  source_id = sifflet_source_v2.example.id
  max_age   = "24h"

  # Also trigger a new metadata refresh whenever any of these values change.
  triggers = {
    credentials_value = sha256(sifflet_credentials.example.value)
  }

  timeouts = {
    create = "2h"
  }
}

# Trigger a metadata refresh without waiting for it to finish.
resource "sifflet_source_v2_metadata_refresh" "no_wait" {
  source_id           = sifflet_source_v2.example.id
  wait_for_completion = false
}
