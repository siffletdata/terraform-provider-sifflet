package source_v2_test

import (
	"fmt"
	"regexp"
	"testing"

	"terraform-provider-sifflet/internal/provider"
	"terraform-provider-sifflet/internal/provider/providertests"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
)

// mysqlSourceWithTestConnection returns the configuration of a MySQL source whose host doesn't exist, so that
// testing the connection to it fails.
func mysqlSourceWithTestConnection(credName string, sourceName string, hostId string, testConnection bool) string {
	return baseConfig(credName) + fmt.Sprintf(`
		resource "sifflet_source_v2" "test" {
			name = "%s"
			test_connection = %t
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
		`, sourceName, testConnection, hostId)
}

func TestAccSourceV2TestConnectionFailsOnCreate(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: provider.TestAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config:      mysqlSourceWithTestConnection(providertests.RandomCredentialsName(), randomSourceName(), providertests.RandomName(), true),
				ExpectError: regexp.MustCompile("Connection test failed"),
			},
		},
	})
}

// For sources whose list of assets is loaded during the test (such as Snowflake), a failure to load it is reported
// by the API as an HTTP error rather than as a failed test.
func TestAccSourceV2TestConnectionFailsToListAssets(t *testing.T) {
	credName := providertests.RandomCredentialsName()
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: provider.TestAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: baseConfig(credName) + fmt.Sprintf(`
					resource "sifflet_source_v2" "test" {
						name = "%s"
						test_connection = true
						parameters = {
							snowflake = {
								account_identifier = "%s"
								warehouse = "warehouse"
								credentials = sifflet_credentials.test.name
							}
						}
					}
					`, randomSourceName(), providertests.RandomName()),
				ExpectError: regexp.MustCompile("Connection test failed"),
			},
		},
	})
}

func TestAccSourceV2TestConnectionOnUpdate(t *testing.T) {
	sourceName := randomSourceName()
	hostId := providertests.RandomName()
	credName := providertests.RandomCredentialsName()

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: provider.TestAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: mysqlSourceWithTestConnection(credName, sourceName, hostId, false),
				Check:  resource.TestCheckResourceAttr("sifflet_source_v2.test", "test_connection", "false"),
			},
			{
				Config: mysqlSourceWithTestConnection(credName, sourceName, hostId, true),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("sifflet_source_v2.test", plancheck.ResourceActionUpdate),
					},
				},
				ExpectError: regexp.MustCompile("Connection test failed"),
			},
		},
	})
}

func TestAccSourceV2TestConnectionNotSupportedForDbt(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: provider.TestAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: providertests.ProviderConfig() + fmt.Sprintf(`
					resource "sifflet_source_v2" "test" {
						name = "%s"
						test_connection = true
						parameters = {
							dbt = {
								target = "target"
								project_name = "project"
							}
						}
					}
					`, randomSourceName()),
				ExpectError: regexp.MustCompile("Connection test not supported"),
			},
		},
	})
}
