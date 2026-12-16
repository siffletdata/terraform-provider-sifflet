package source_v2_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"testing"
	"time"

	"terraform-provider-sifflet/internal/provider"
	"terraform-provider-sifflet/internal/provider/providertests"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// The metadata refresh of these MySQL sources always fails, since their host doesn't exist.
func failingSourceConfig(credName string, sourceName string, hostId string, refreshConfig string) string {
	return mysqlSourceConfig(credName, sourceName, hostId, "") + fmt.Sprintf(`
		resource "sifflet_source_v2_metadata_refresh" "test" {
			source_id = sifflet_source_v2.test.id
			%s
		}
		`, refreshConfig)
}

// refreshableSourceConfig returns a configuration refreshing the source given by SIFFLET_TEST_REFRESHABLE_SOURCE_ID.
func refreshableSourceConfig(sourceID string, refreshConfig string) string {
	return providertests.ProviderConfig() + fmt.Sprintf(`
		resource "sifflet_source_v2_metadata_refresh" "test" {
			source_id = "%s"
			timeouts = { create = "30m" }
			%s
		}
		`, sourceID, refreshConfig)
}

// Testing a successful metadata refresh requires a source with valid credentials, which the test instance doesn't
// necessarily have: this test only runs when SIFFLET_TEST_REFRESHABLE_SOURCE_ID is the ID of an existing source whose
// metadata refresh succeeds. The source isn't modified, apart from being refreshed.
func TestAccSourceV2MetadataRefreshSuccess(t *testing.T) {
	sourceID := os.Getenv("SIFFLET_TEST_REFRESHABLE_SOURCE_ID")
	if sourceID == "" {
		t.Skip("SIFFLET_TEST_REFRESHABLE_SOURCE_ID is not set")
	}

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: provider.TestAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: refreshableSourceConfig(sourceID, ""),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet("sifflet_source_v2_metadata_refresh.test", "id"),
					resource.TestCheckResourceAttr("sifflet_source_v2_metadata_refresh.test", "last_run_status", "SUCCESS"),
					resource.TestCheckResourceAttrSet("sifflet_source_v2_metadata_refresh.test", "last_run_started_at"),
				),
			},
			// The refresh is recent enough: nothing to do.
			{
				Config: refreshableSourceConfig(sourceID, `max_age = "1h"`),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("sifflet_source_v2_metadata_refresh.test", plancheck.ResourceActionUpdate),
					},
				},
			},
			// A max_age shorter than the age of the last refresh plans a new refresh.
			{
				PreConfig: func() { time.Sleep(2 * time.Second) },
				Config:    refreshableSourceConfig(sourceID, `max_age = "1s"`),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("sifflet_source_v2_metadata_refresh.test", plancheck.ResourceActionDestroyBeforeCreate),
					},
				},
				Check: resource.TestCheckResourceAttr("sifflet_source_v2_metadata_refresh.test", "last_run_status", "SUCCESS"),
				// The refresh is already older than max_age when the plan following the apply is computed.
				ExpectNonEmptyPlan: true,
			},
		},
	})
}

func TestAccSourceV2MetadataRefreshFailure(t *testing.T) {
	sourceName := randomSourceName()
	hostId := providertests.RandomName()
	credName := providertests.RandomCredentialsName()

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: provider.TestAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config:      failingSourceConfig(credName, sourceName, hostId, `timeouts = { create = "15m" }`),
				ExpectError: regexp.MustCompile("Metadata refresh failed"),
			},
		},
	})
}

func TestAccSourceV2MetadataRefreshNoWait(t *testing.T) {
	sourceName := randomSourceName()
	hostId := providertests.RandomName()
	credName := providertests.RandomCredentialsName()
	var sourceID string

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: provider.TestAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: failingSourceConfig(credName, sourceName, hostId, `wait_for_completion = false`),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet("sifflet_source_v2_metadata_refresh.test", "id"),
					resource.TestCheckResourceAttrPair(
						"sifflet_source_v2_metadata_refresh.test", "source_id",
						"sifflet_source_v2.test", "id",
					),
					func(s *terraform.State) error {
						sourceID = s.RootModule().Resources["sifflet_source_v2.test"].Primary.ID
						return nil
					},
				),
			},
			// Changing wait_for_completion doesn't trigger a new refresh.
			{
				Config: failingSourceConfig(credName, sourceName, hostId, `
					wait_for_completion = true
					timeouts = { create = "15m" }
				`),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("sifflet_source_v2_metadata_refresh.test", plancheck.ResourceActionUpdate),
					},
				},
			},
			// Changing the triggers triggers a new refresh.
			{
				Config: failingSourceConfig(credName, sourceName, hostId, `
					wait_for_completion = false
					triggers = { version = "2" }
				`),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("sifflet_source_v2_metadata_refresh.test", plancheck.ResourceActionDestroyBeforeCreate),
					},
				},
			},
			// Once the refresh failed, max_age plans a new refresh (which fails too).
			{
				PreConfig: func() { waitForLastRunStatus(t, sourceID, "FAILURE") },
				Config: failingSourceConfig(credName, sourceName, hostId, `
					max_age = "24h"
					triggers = { version = "2" }
					timeouts = { create = "15m" }
				`),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("sifflet_source_v2_metadata_refresh.test", plancheck.ResourceActionDestroyBeforeCreate),
					},
				},
				ExpectError: regexp.MustCompile("Metadata refresh failed"),
			},
		},
	})
}

func TestAccSourceV2MetadataRefreshInvalidConfig(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: provider.TestAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: providertests.ProviderConfig() + `
					resource "sifflet_source_v2_metadata_refresh" "test" {
						source_id = "00000000-0000-0000-0000-000000000000"
						max_age = "1d"
					}
				`,
				ExpectError: regexp.MustCompile("Invalid duration"),
			},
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

// waitForLastRunStatus waits until the last metadata refresh of the source has the given status.
func waitForLastRunStatus(t *testing.T, sourceID string, status string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	client, err := providertests.ClientForTests(ctx)
	if err != nil {
		t.Fatalf("Error creating HTTP client: %s", err)
	}
	id, err := uuid.Parse(sourceID)
	if err != nil {
		t.Fatalf("Error parsing source id %q: %s", sourceID, err)
	}
	for {
		res, err := client.PublicGetSourceV2WithResponse(ctx, id)
		if err != nil {
			t.Fatalf("Error reading source: %s", err)
		}
		var source struct {
			LastRun *struct {
				Status string `json:"status"`
			} `json:"lastRun"`
		}
		if err := json.Unmarshal(res.Body, &source); err != nil {
			t.Fatalf("Error decoding source: %s", err)
		}
		if source.LastRun != nil && source.LastRun.Status == status {
			return
		}
		select {
		case <-ctx.Done():
			t.Fatalf("Timed out waiting for the last run of source %s to be %s", sourceID, status)
		case <-time.After(5 * time.Second):
		}
	}
}
