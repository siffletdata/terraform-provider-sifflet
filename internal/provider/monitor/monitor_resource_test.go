package monitor_test

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	sifflet "terraform-provider-sifflet/internal/client"
	"terraform-provider-sifflet/internal/provider"
	"terraform-provider-sifflet/internal/provider/providertests"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

func init() {
	resource.AddTestSweepers("sifflet_monitor", &resource.Sweeper{
		Name: "sifflet_monitor",
		F: func(region string) error {
			ctx := context.Background()
			client, err := provider.ClientForSweepers(ctx)
			if err != nil {
				return fmt.Errorf("Error creating HTTP client: %s", err)
			}

			prefix := providertests.AcceptanceTestPrefix()
			itemsPerPage := int32(-1)
			monitors, err := client.GetAllRuleWithResponse(ctx, &sifflet.GetAllRuleParams{
				TextSearch:   &prefix,
				ItemsPerPage: &itemsPerPage,
			})
			if err != nil {
				return fmt.Errorf("Error listing monitors: %s", err)
			}
			if monitors.JSON200 == nil {
				return fmt.Errorf("Error listing monitors: status code %s", monitors.Status())
			}
			for _, monitor := range monitors.JSON200.SearchRules.Data {
				if !strings.HasPrefix(monitor.Name, prefix) {
					continue
				}
				deleteResponse, err := client.PublicDeleteMonitorV2WithResponse(ctx, monitor.Id)
				if err != nil {
					return fmt.Errorf("Error deleting monitor %s: %s", monitor.Name, err)
				}
				if deleteResponse.StatusCode() != http.StatusNoContent && deleteResponse.StatusCode() != http.StatusNotFound {
					return fmt.Errorf("Error deleting monitor %s: status code %d", monitor.Name, deleteResponse.StatusCode())
				}
				fmt.Printf("Deleted dangling monitor with id %s and name %s\n", monitor.Id, monitor.Name)
			}
			return nil
		},
	})
}

// testDataset returns the URI of the dataset on which the monitors of the acceptance tests are created, and the name
// of one of its columns.
func testDataset(t *testing.T) (string, string) {
	t.Helper()
	return providertests.BigQueryTableURI(t, "orders"), "customer_email"
}

func TestAccMonitorBasic(t *testing.T) {
	datasetURI, _ := testDataset(t)
	name := providertests.RandomName()

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: provider.TestAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// A minimal monitor: every optional attribute gets the default value of the API.
			{
				Config: providertests.ProviderConfig() + fmt.Sprintf(`
					resource "sifflet_monitor" "test" {
						name     = "%s"
						datasets = [{ uri = "%s" }]
						parameters = {
							volume = {}
						}
					}
				`, name, datasetURI),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						// The kind is known before the monitor is created.
						plancheck.ExpectKnownValue("sifflet_monitor.test",
							tfjsonpath.New("parameters").AtMapKey("kind"),
							knownvalue.StringExact("volume"),
						),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("sifflet_monitor.test", "id"),
					resource.TestCheckResourceAttr("sifflet_monitor.test", "name", name),
					resource.TestCheckResourceAttr("sifflet_monitor.test", "severity", "LOW"),
					resource.TestCheckResourceAttr("sifflet_monitor.test", "parameters.kind", "volume"),
					resource.TestCheckResourceAttr("sifflet_monitor.test", "parameters.volume.threshold.dynamic.sensitivity", "25"),
					resource.TestCheckResourceAttr("sifflet_monitor.test", "parameters.volume.time_window.full_scan.excluded_calendars.#", "0"),
					resource.TestCheckNoResourceAttr("sifflet_monitor.test", "schedule"),
					resource.TestCheckResourceAttr("sifflet_monitor.test", "muting.mode", "NOT_MUTED"),
					resource.TestCheckResourceAttr("sifflet_monitor.test", "incident_settings.create_on_failure", "true"),
					resource.TestCheckResourceAttr("sifflet_monitor.test", "notification_settings.disables_global_notifications", "false"),
					resource.TestCheckResourceAttr("sifflet_monitor.test", "tags.#", "0"),
				),
			},
			// Updating the parameters doesn't replace the monitor.
			{
				Config: providertests.ProviderConfig() + fmt.Sprintf(`
					resource "sifflet_monitor" "test" {
						name        = "%s"
						description = "Updated description"
						severity    = "HIGH"
						datasets    = [{ uri = "%s" }]
						parameters = {
							volume = {
								threshold = {
									static = {
										min = 1
										max = 1000000
									}
								}
							}
						}
						schedule = {
							cron_expression = "0 6 * * *"
							timezone        = "Europe/Paris"
						}
						muting = {
							mode = "INDEFINITE"
						}
					}
				`, name, datasetURI),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("sifflet_monitor.test", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("sifflet_monitor.test", "description", "Updated description"),
					resource.TestCheckResourceAttr("sifflet_monitor.test", "severity", "HIGH"),
					resource.TestCheckResourceAttr("sifflet_monitor.test", "parameters.volume.threshold.static.min", "1"),
					resource.TestCheckResourceAttr("sifflet_monitor.test", "parameters.volume.threshold.static.max", "1000000"),
					resource.TestCheckNoResourceAttr("sifflet_monitor.test", "parameters.volume.threshold.dynamic"),
					resource.TestCheckResourceAttr("sifflet_monitor.test", "schedule.cron_expression", "0 6 * * *"),
					resource.TestCheckResourceAttr("sifflet_monitor.test", "muting.mode", "INDEFINITE"),
				),
			},
			// Removing optional attributes resets them to their defaults.
			{
				Config: providertests.ProviderConfig() + fmt.Sprintf(`
					resource "sifflet_monitor" "test" {
						name     = "%s"
						severity = "LOW"
						datasets = [{ uri = "%s" }]
						parameters = {
							volume = {}
						}
					}
				`, name, datasetURI),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("sifflet_monitor.test", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckNoResourceAttr("sifflet_monitor.test", "description"),
					resource.TestCheckNoResourceAttr("sifflet_monitor.test", "schedule"),
					resource.TestCheckResourceAttr("sifflet_monitor.test", "severity", "LOW"),
					resource.TestCheckResourceAttr("sifflet_monitor.test", "parameters.volume.threshold.dynamic.sensitivity", "25"),
					resource.TestCheckResourceAttr("sifflet_monitor.test", "muting.mode", "NOT_MUTED"),
				),
			},
			{
				ResourceName:      "sifflet_monitor.test",
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateVerifyIgnore: []string{
					// The API returns both the ID and the URI of datasets: on import, both are read.
					"datasets",
					"timeouts",
				},
			},
		},
	})
}

func TestAccMonitorChangeKind(t *testing.T) {
	datasetURI, column := testDataset(t)
	name := providertests.RandomName()

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: provider.TestAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: providertests.ProviderConfig() + fmt.Sprintf(`
					resource "sifflet_monitor" "test" {
						name     = "%s"
						severity = "LOW"
						datasets = [{ uri = "%s" }]
						parameters = {
							volume = {}
						}
					}
				`, name, datasetURI),
			},
			// The kind of a monitor can't be changed: the monitor is replaced.
			{
				Config: providertests.ProviderConfig() + fmt.Sprintf(`
					resource "sifflet_monitor" "test" {
						name     = "%s"
						severity = "LOW"
						datasets = [{ uri = "%[2]s" }]
						parameters = {
							nulls = {
								field = {
									dataset = { uri = "%[2]s" }
									column  = "%[3]s"
								}
								null_values = "NULL_AND_EMPTY"
							}
						}
					}
				`, name, datasetURI, column),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("sifflet_monitor.test", plancheck.ResourceActionDestroyBeforeCreate),
						plancheck.ExpectKnownValue("sifflet_monitor.test",
							tfjsonpath.New("parameters").AtMapKey("kind"),
							knownvalue.StringExact("nulls"),
						),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("sifflet_monitor.test", "parameters.kind", "nulls"),
					resource.TestCheckResourceAttr("sifflet_monitor.test", "parameters.nulls.field.column", column),
					resource.TestCheckResourceAttr("sifflet_monitor.test", "parameters.nulls.field.dataset.uri", datasetURI),
					resource.TestCheckNoResourceAttr("sifflet_monitor.test", "parameters.nulls.field.dataset.id"),
					resource.TestCheckResourceAttr("sifflet_monitor.test", "parameters.nulls.null_values", "NULL_AND_EMPTY"),
				),
			},
		},
	})
}

func TestAccMonitorFieldMonitor(t *testing.T) {
	datasetURI, column := testDataset(t)
	name := providertests.RandomName()

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: provider.TestAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: providertests.ProviderConfig() + fmt.Sprintf(`
					resource "sifflet_monitor" "test" {
						name     = "%s"
						severity = "LOW"
						datasets = [{ uri = "%[2]s" }]
						parameters = {
							metrics = {
								metric = {
									distinct_count = {
										field = {
											dataset = { uri = "%[2]s" }
											column  = "%[3]s"
										}
									}
								}
								threshold = {
									relative = {
										max = 10
									}
								}
								time_window = {
									incremental_scan = {
										base_period    = "HOURLY"
										offset_periods = 2
									}
								}
							}
						}
						incident_settings = {
							create_on_failure = false
						}
						notification_settings = {
							disables_global_notifications = true
						}
					}
				`, name, datasetURI, column),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("sifflet_monitor.test", "parameters.metrics.metric.distinct_count.field.column", column),
					resource.TestCheckResourceAttr("sifflet_monitor.test", "parameters.metrics.threshold.relative.max", "10"),
					resource.TestCheckResourceAttr("sifflet_monitor.test", "parameters.metrics.threshold.relative.comparison_mode", "PERCENTAGE_DIFFERENCE"),
					resource.TestCheckResourceAttr("sifflet_monitor.test", "parameters.metrics.time_window.incremental_scan.base_period", "HOURLY"),
					resource.TestCheckResourceAttr("sifflet_monitor.test", "parameters.metrics.time_window.incremental_scan.offset_periods", "2"),
					resource.TestCheckResourceAttr("sifflet_monitor.test", "parameters.metrics.time_window.incremental_scan.lookback_periods", "0"),
					// Sifflet picks the time field.
					resource.TestCheckNoResourceAttr("sifflet_monitor.test", "parameters.metrics.time_window.incremental_scan.field"),
					resource.TestCheckResourceAttr("sifflet_monitor.test", "incident_settings.create_on_failure", "false"),
					resource.TestCheckResourceAttr("sifflet_monitor.test", "notification_settings.disables_global_notifications", "true"),
					resource.TestCheckNoResourceAttr("sifflet_monitor.test", "notification_settings.custom_notifications"),
				),
			},
			{
				ResourceName:            "sifflet_monitor.test",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"datasets", "parameters.metrics.metric.distinct_count.field.dataset", "timeouts"},
			},
		},
	})
}

// Notification destinations must exist in Sifflet, and can't be created with the API: the test only sets the
// other attributes of custom notifications (the destinations are covered by the unit tests).
func TestAccMonitorNotifications(t *testing.T) {
	datasetURI, _ := testDataset(t)
	name := providertests.RandomName()
	config := func(notificationSettings string) string {
		return providertests.ProviderConfig() + fmt.Sprintf(`
			resource "sifflet_monitor" "test" {
				name     = "%s"
				severity = "LOW"
				datasets = [{ uri = "%s" }]
				parameters = {
					freshness = {}
				}
				%s
			}
		`, name, datasetURI, notificationSettings)
	}

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: provider.TestAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: config(`
					notification_settings = {
						disables_global_notifications = true
						custom_notifications = {
							message              = "Data is late"
							custom_email_subject = "Late data"
						}
					}
				`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckNoResourceAttr("sifflet_monitor.test", "parameters.freshness.threshold.dynamic"),
					resource.TestCheckResourceAttr("sifflet_monitor.test", "notification_settings.disables_global_notifications", "true"),
					resource.TestCheckResourceAttr("sifflet_monitor.test", "notification_settings.custom_notifications.message", "Data is late"),
					resource.TestCheckResourceAttr("sifflet_monitor.test", "notification_settings.custom_notifications.custom_email_subject", "Late data"),
					resource.TestCheckResourceAttr("sifflet_monitor.test", "notification_settings.custom_notifications.notification_destinations.#", "0"),
				),
			},
			{
				ResourceName:            "sifflet_monitor.test",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"datasets", "timeouts"},
			},
			// Removing the notification settings goes back to the global notification rules.
			{
				Config: config(""),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("sifflet_monitor.test", "notification_settings.disables_global_notifications", "false"),
					resource.TestCheckNoResourceAttr("sifflet_monitor.test", "notification_settings.custom_notifications"),
				),
			},
		},
	})
}

// A monitor on two datasets.
func TestAccMonitorReferentialIntegrity(t *testing.T) {
	ordersURI := providertests.BigQueryTableURI(t, "orders")
	customersURI := providertests.BigQueryTableURI(t, "customers")
	name := providertests.RandomName()

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: provider.TestAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// datasets is omitted: it defaults to the datasets of both sides.
			{
				Config: providertests.ProviderConfig() + fmt.Sprintf(`
					resource "sifflet_monitor" "test" {
						name     = "%s"
						severity = "LOW"
						parameters = {
							referential_integrity = {
								match_type = "LEFT_ON_RIGHT"
								left = {
									dataset         = { uri = "%[2]s" }
									columns         = ["customer_id"]
									where_statement = "status != 'CANCELLED'"
								}
								right = {
									dataset = { uri = "%[3]s" }
									columns = ["id"]
								}
							}
						}
					}
				`, name, ordersURI, customersURI),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("sifflet_monitor.test", "datasets.#", "2"),
					resource.TestCheckResourceAttr("sifflet_monitor.test", "parameters.referential_integrity.left.dataset.uri", ordersURI),
					resource.TestCheckResourceAttr("sifflet_monitor.test", "parameters.referential_integrity.right.dataset.uri", customersURI),
					resource.TestCheckResourceAttr("sifflet_monitor.test", "parameters.referential_integrity.right.columns.0", "id"),
				),
			},
			{
				ResourceName:      "sifflet_monitor.test",
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateVerifyIgnore: []string{
					"datasets",
					"parameters.referential_integrity.left.dataset",
					"parameters.referential_integrity.right.dataset",
					"timeouts",
				},
			},
		},
	})
}
