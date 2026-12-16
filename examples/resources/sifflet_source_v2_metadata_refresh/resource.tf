# Wait for the first metadata refresh of a source before creating resources that
# depend on its assets.
resource "sifflet_source_v2_metadata_refresh" "example" {
  source_id = sifflet_source_v2.example.id
}

# Make sure the source was refreshed successfully in the last day.
resource "time_rotating" "daily" {
  rotation_days = 1
}

resource "sifflet_source_v2_metadata_refresh" "daily" {
  source_id       = sifflet_source_v2.example.id
  refreshed_after = time_rotating.daily.rfc3339

  timeouts = {
    create = "1h"
  }
}

# Start a metadata refresh without waiting for it to finish.
resource "sifflet_source_v2_metadata_refresh" "no_wait" {
  source_id           = sifflet_source_v2.example.id
  wait_for_completion = false
}
