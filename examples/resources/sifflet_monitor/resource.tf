# A volume monitor using the default dynamic threshold.
resource "sifflet_monitor" "volume" {
  name     = "Orders volume"
  datasets = [{ uri = "snowflake://my-account.my_database.my_schema.orders" }]
  parameters = {
    # Pass the parameter block that matches the monitor kind.
    volume = {
      threshold = {
        # Sifflet learns the expected number of rows, and raises an anomaly when it changes.
        dynamic = {
          sensitivity = 25
        }
      }
    }
  }
  schedule = {
    cron_expression = "0 6 * * *"
    timezone        = "Europe/Paris"
  }
}

# A null values monitor on a column, scanned incrementally.
resource "sifflet_monitor" "nulls" {
  name        = "Customer email is never empty"
  description = "Every order must have a customer email."
  severity    = "CRITICAL"
  datasets    = [{ uri = "snowflake://my-account.my_database.my_schema.orders" }]
  parameters = {
    nulls = {
      field = {
        dataset = { uri = "snowflake://my-account.my_database.my_schema.orders" }
        column  = "customer_email"
      }
      null_values = "NULL_AND_EMPTY"
      threshold = {
        static = {
          max = 0
        }
      }
      time_window = {
        incremental_scan = {
          # Sifflet picks the time field of the dataset when `field` isn't set.
          base_period = "DAILY"
        }
      }
    }
  }
  notification_settings = {
    disables_global_notifications = true
    custom_notifications = {
      notification_destinations = [
        { slack = { channel_name = "data-alerts" } },
        { mail = { email = "data-team@example.com" } },
      ]
      message = "Some orders have no customer email."
    }
  }
}

# A monitor on the rows matching a SQL condition, here with no expected row.
resource "sifflet_monitor" "sql" {
  name     = "No negative amounts"
  severity = "MODERATE"
  datasets = [{ uri = "snowflake://my-account.my_database.my_schema.orders" }]
  parameters = {
    sql_condition = {
      sql = "amount < 0"
      threshold = {
        static = {
          max = 0
        }
      }
    }
  }
  tags = [{ name = "finance" }]
}
