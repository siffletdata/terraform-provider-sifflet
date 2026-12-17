package source_v2_metadata_refresh_test

import (
	"fmt"
	"os"
	"regexp"
	"testing"
	"time"

	"terraform-provider-sifflet/internal/provider"
	"terraform-provider-sifflet/internal/provider/providertests"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
)

// failingSourceConfig returns the configuration of a MySQL source, whose metadata refresh always fails since its
// host doesn't exist, and of a sifflet_source_v2_metadata_refresh resource for this source.
// Leftover sources are deleted by the sweeper of sifflet_source_v2.
func failingSourceConfig(credName string, sourceName string, refreshConfig string) string {
	return providertests.ProviderConfig() + fmt.Sprintf(`
		resource "sifflet_credentials" "test" {
			name = "%s"
			value = "Value"
		}

		resource "sifflet_source_v2" "test" {
			name = "%s"
			parameters = {
				mysql = {
					host = "%s"
					port = "3306"
					database = "database"
					mysql_tls_version = "TLS_V_1_2"
					credentials = sifflet_credentials.test.name
				}
			}
		}

		resource "sifflet_source_v2_metadata_refresh" "test" {
			source_id = sifflet_source_v2.test.id
			%s
		}
		`, credName, sourceName, providertests.RandomName(), refreshConfig)
}

// Testing a successful metadata refresh requires a source with valid credentials, which the test instance doesn't
// necessarily have: this test only runs when SIFFLET_TEST_REFRESHABLE_SOURCE_ID is the ID of an existing source whose
// metadata refresh succeeds. The source isn't modified, apart from being refreshed.
func TestAccSourceV2MetadataRefreshSuccess(t *testing.T) {
	sourceID := os.Getenv("SIFFLET_TEST_REFRESHABLE_SOURCE_ID")
	if sourceID == "" {
		t.Skip("SIFFLET_TEST_REFRESHABLE_SOURCE_ID is not set")
	}
	var lastRunStartedAt string

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: provider.TestAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: providertests.ProviderConfig() + fmt.Sprintf(`
					resource "sifflet_source_v2_metadata_refresh" "test" {
						source_id = "%s"
						timeouts = { create = "30m" }
					}
					`, sourceID),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet("sifflet_source_v2_metadata_refresh.test", "id"),
					resource.TestCheckResourceAttr("sifflet_source_v2_metadata_refresh.test", "last_run_status", "SUCCESS"),
					resource.TestCheckResourceAttrWith("sifflet_source_v2_metadata_refresh.test", "last_run_started_at", func(value string) error {
						lastRunStartedAt = value
						return nil
					}),
				),
			},
			// The refresh of the previous step satisfies refreshed_after: no new refresh.
			{
				Config: providertests.ProviderConfig() + fmt.Sprintf(`
					resource "sifflet_source_v2_metadata_refresh" "test" {
						source_id = "%s"
						refreshed_after = "2000-01-01T00:00:00Z"
					}
					`, sourceID),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("sifflet_source_v2_metadata_refresh.test", plancheck.ResourceActionDestroyBeforeCreate),
					},
				},
				Check: resource.TestCheckResourceAttrWith("sifflet_source_v2_metadata_refresh.test", "last_run_started_at", func(value string) error {
					if value != lastRunStartedAt {
						return fmt.Errorf("expected no new refresh (last refresh started at %s), got a refresh started at %s", lastRunStartedAt, value)
					}
					return nil
				}),
			},
		},
	})
}

func TestAccSourceV2MetadataRefreshFailure(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: provider.TestAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config:      failingSourceConfig(providertests.RandomCredentialsName(), providertests.RandomName(), `timeouts = { create = "15m" }`),
				ExpectError: regexp.MustCompile("Metadata refresh failed"),
			},
		},
	})
}

func TestAccSourceV2MetadataRefreshNoWait(t *testing.T) {
	credName := providertests.RandomCredentialsName()
	sourceName := providertests.RandomName()

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: provider.TestAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: failingSourceConfig(credName, sourceName, `wait_for_completion = false`),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet("sifflet_source_v2_metadata_refresh.test", "id"),
					resource.TestCheckResourceAttrPair(
						"sifflet_source_v2_metadata_refresh.test", "source_id",
						"sifflet_source_v2.test", "id",
					),
				),
			},
			// Changing wait_for_completion doesn't refresh the source again.
			{
				Config: failingSourceConfig(credName, sourceName, `wait_for_completion = true`),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("sifflet_source_v2_metadata_refresh.test", plancheck.ResourceActionUpdate),
					},
				},
			},
			// Changing the triggers refreshes the source again.
			{
				Config: failingSourceConfig(credName, sourceName, `
					wait_for_completion = false
					triggers = { version = "2" }
				`),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("sifflet_source_v2_metadata_refresh.test", plancheck.ResourceActionDestroyBeforeCreate),
					},
				},
			},
		},
	})
}

// With refreshed_after set to the timestamp of a time_rotating resource, the source is refreshed again after each
// rotation (the last refresh of this source failed, so it doesn't satisfy refreshed_after).
func TestAccSourceV2MetadataRefreshPeriodic(t *testing.T) {
	config := failingSourceConfig(providertests.RandomCredentialsName(), providertests.RandomName(), `
		wait_for_completion = false
		refreshed_after = time_rotating.test.rfc3339
	`) + `
		resource "time_rotating" "test" {
			rotation_minutes = 1
		}
	`

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: provider.TestAccProtoV6ProviderFactories,
		ExternalProviders: map[string]resource.ExternalProvider{
			"time": {Source: "hashicorp/time"},
		},
		Steps: []resource.TestStep{
			{
				Config: config,
			},
			{
				PreConfig: func() { time.Sleep(70 * time.Second) },
				Config:    config,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("sifflet_source_v2_metadata_refresh.test", plancheck.ResourceActionDestroyBeforeCreate),
					},
				},
			},
		},
	})
}

func TestAccSourceV2MetadataRefreshInvalidRefreshedAfter(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: provider.TestAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: providertests.ProviderConfig() + `
					resource "sifflet_source_v2_metadata_refresh" "test" {
						source_id = "00000000-0000-0000-0000-000000000000"
						refreshed_after = "yesterday"
					}
				`,
				ExpectError: regexp.MustCompile("Invalid RFC3339 String Value"),
			},
		},
	})
}

func TestAccSourceV2MetadataRefreshUnknownSource(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: provider.TestAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: providertests.ProviderConfig() + `
					resource "sifflet_source_v2_metadata_refresh" "test" {
						source_id = "00000000-0000-0000-0000-000000000000"
					}
				`,
				ExpectError: regexp.MustCompile("does not exist"),
			},
		},
	})
}
