package source_v2_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	sifflet "terraform-provider-sifflet/internal/client"
	"terraform-provider-sifflet/internal/provider"
	"terraform-provider-sifflet/internal/provider/providertests"
	"testing"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

func init() {
	resource.AddTestSweepers("sifflet_source_v2", &resource.Sweeper{
		Name: "sifflet_source_v2",
		F: func(region string) error {
			ctx := context.Background()
			client, err := provider.ClientForSweepers(ctx)
			if err != nil {
				return fmt.Errorf("Error creating HTTP client: %s", err)
			}

			sources, err := client.PublicGetSourcesV2WithResponse(ctx)
			if err != nil {
				return fmt.Errorf("Error listing sources: %s", err)
			}
			if sources.StatusCode() != 200 {
				return fmt.Errorf("Error listing source: status code %s", sources.Status())
			}
			var errs []error
			for _, source := range sources.JSON200.Data {
				sourceId, sourceName, err := sourceIdAndName(source)
				if err != nil {
					errs = append(errs, fmt.Errorf("Error reading source: %s", err))
					continue
				}
				if strings.HasPrefix(sourceName, providertests.AcceptanceTestPrefix()) {
					deleteResponse, err := client.PublicDeleteSourceV2WithResponse(ctx, sourceId)
					if err != nil {
						errs = append(errs, fmt.Errorf("Error deleting source %s: %s", sourceName, err))
						continue
					}
					if deleteResponse.StatusCode() != http.StatusNoContent {
						errs = append(errs, fmt.Errorf("Error deleting source %s: status code %d", sourceName, deleteResponse.StatusCode()))
						continue
					}
					fmt.Printf("Deleted dangling source v2 with id %s and name %s\n", sourceId, sourceName)
				}
			}
			return errors.Join(errs...)
		},
	})
}

// sourceIdAndName returns the ID and the name of a source returned by the API.
func sourceIdAndName(item sifflet.PublicPageDtoPublicGetSourceV2Dto_Data_Item) (uuid.UUID, string, error) {
	raw, err := item.MarshalJSON()
	if err != nil {
		return uuid.Nil, "", err
	}
	var source struct {
		Id   uuid.UUID `json:"id"`
		Name string    `json:"name"`
	}
	if err := json.Unmarshal(raw, &source); err != nil {
		return uuid.Nil, "", err
	}
	return source.Id, source.Name, nil
}

func randomSourceName() string {
	return providertests.RandomName()
}

func baseConfig(credName string) string {
	return providertests.ProviderConfig() + fmt.Sprintf(`
    resource "sifflet_credentials" "test" {
		name = "%s"
		description = "Description"
		value = "Value"
	}
	`, credName)
}

// MySQL sources are also used for testing specific attributes and behaviours of the sifflet_source resource.
// For other source types, we only do a simple create/destroy test.
func TestAccSourceV2Basic(t *testing.T) {
	sourceName := randomSourceName()
	hostId := providertests.RandomName()
	credName := providertests.RandomCredentialsName()

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: provider.TestAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: baseConfig(credName) + fmt.Sprintf(`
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
						`, sourceName, hostId),
				// Check that the source_type attribute is known even before the source is created
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectKnownValue("sifflet_source_v2.test",
							tfjsonpath.New("parameters").AtMapKey("source_type"),
							knownvalue.StringExact("mysql"),
						),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet("sifflet_source_v2.test", "id"),
					resource.TestCheckResourceAttr("sifflet_source_v2.test", "name", sourceName),
					resource.TestCheckResourceAttr("sifflet_source_v2.test", "parameters.source_type", "mysql"),
					resource.TestCheckResourceAttr("sifflet_source_v2.test", "parameters.mysql.host", hostId),
				),
			},
			// Test database name update, should not trigger replacement
			{
				Config: baseConfig(credName) + fmt.Sprintf(`
						resource "sifflet_source_v2" "test" {
							name = "%s"
							parameters = {
								mysql = {
									host = "%s"
									port = "3306"
									database = "database_new"
									mysql_tls_version = "TLS_V_1_2"
									credentials = sifflet_credentials.test.name
								}
							}
						}
						`, sourceName, hostId),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("sifflet_source_v2.test", "parameters.mysql.database", "database_new"),
				),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("sifflet_source_v2.test", plancheck.ResourceActionUpdate),
					},
				},
			},
			// Test name update, should not trigger replacement
			{
				Config: baseConfig(credName) + fmt.Sprintf(`
						resource "sifflet_source_v2" "test" {
							name = "%s-2"
							parameters = {
								mysql = {
									host = "%s"
									port = "3306"
									database = "database_new"
									mysql_tls_version = "TLS_V_1_2"
									credentials = sifflet_credentials.test.name
								}
							}
						}
						`, sourceName, hostId),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("sifflet_source_v2.test", "name", fmt.Sprintf("%s-2", sourceName)),
				),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("sifflet_source_v2.test", plancheck.ResourceActionUpdate),
					},
				},
			},
			// Test parameters update, different source (requires replacement)
			{
				Config: baseConfig(credName) + fmt.Sprintf(`
						resource "sifflet_source_v2" "test" {
							name = "%s-2"
							parameters = {
								tableau = {
									site = "%s"
									host = "host"
									credentials = sifflet_credentials.test.name
								}
							}
						}
						`, sourceName, hostId),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("sifflet_source_v2.test", "parameters.tableau.host", "host"),
					resource.TestCheckResourceAttr("sifflet_source_v2.test", "parameters.source_type", "tableau"),
				),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("sifflet_source_v2.test", plancheck.ResourceActionDestroyBeforeCreate),
						// Check that the source_type attribute is known even before the source is created
						plancheck.ExpectKnownValue("sifflet_source_v2.test",
							tfjsonpath.New("parameters").AtMapKey("source_type"),
							knownvalue.StringExact("tableau"),
						),
					},
				},
			},
		},
	})
}

// Test all data source types.
func TestAccSourceInvalidConfigV2(t *testing.T) {
	sourceName := randomSourceName()
	hostId := providertests.RandomName()
	credName := providertests.RandomCredentialsName()

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: provider.TestAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: baseConfig(credName) + fmt.Sprintf(`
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
								databricks = {
									host = "host"
									http_path = "http_path"
									port = 32
									credentials = sifflet_credentials.test.name
								}
							}
						}
						`, sourceName, hostId),
				ExpectError: regexp.MustCompile("Exactly one of these attributes must be configured"),
			},
			{
				// Redshift: credentials and role_arn are mutually exclusive
				Config: baseConfig(credName) + fmt.Sprintf(`
						resource "sifflet_source_v2" "test" {
							name = "%s"
							parameters = {
								redshift = {
									default_database = "dev"
									host = "%s"
									port = 5439
									credentials = sifflet_credentials.test.name
									role_arn = "arn:aws:iam::123456789012:role/role"
								}
							}
						}
						`, sourceName, hostId),
				ExpectError: regexp.MustCompile("Invalid Attribute Combination"),
			},
			{
				// Redshift: one of credentials or role_arn is required
				Config: baseConfig(credName) + fmt.Sprintf(`
						resource "sifflet_source_v2" "test" {
							name = "%s"
							parameters = {
								redshift = {
									default_database = "dev"
									host = "%s"
									port = 5439
								}
							}
						}
						`, sourceName, hostId),
				ExpectError: regexp.MustCompile("Invalid Attribute Combination"),
			},
		},
	})
}

func TestAccSourceParamsV2(t *testing.T) {
	sourceName := randomSourceName()
	project := providertests.RandomName()
	host := providertests.RandomName()
	accountId := providertests.RandomName()
	clientId := providertests.RandomName()
	accountIdentifier := providertests.RandomName()
	athenaDatasource := providertests.RandomName()
	credName := providertests.RandomCredentialsName()

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: provider.TestAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: baseConfig(credName) + fmt.Sprintf(`
			resource "sifflet_source_v2" "test" {
				name = "%s-dbt"
				parameters = {
					dbt = {
						target = "target"
						project_name = "%s"
					}
				}
			}
			`, sourceName, project),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("sifflet_source_v2.test", "name", fmt.Sprintf("%s-dbt", sourceName)),
					resource.TestCheckResourceAttr("sifflet_source_v2.test", "parameters.source_type", "dbt"),
					resource.TestCheckResourceAttr("sifflet_source_v2.test", "parameters.dbt.project_name", project),
				),
			},
			{
				Config: baseConfig(credName) + fmt.Sprintf(`
			resource "sifflet_source_v2" "test" {
				name = "%s-airflow"
				parameters = {
					airflow = {
						host = "%s"
						port = 3000
						credentials = sifflet_credentials.test.name
					}
				}
			}
			`, sourceName, host),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("sifflet_source_v2.test", "name", fmt.Sprintf("%s-airflow", sourceName)),
					resource.TestCheckResourceAttr("sifflet_source_v2.test", "parameters.source_type", "airflow"),
					resource.TestCheckResourceAttr("sifflet_source_v2.test", "parameters.airflow.host", host),
				),
			},
			{
				Config: baseConfig(credName) + fmt.Sprintf(`
			resource "sifflet_source_v2" "test" {
				name = "%s-athena"
				parameters = {
					athena = {
						datasource = "%s"
						region = "region"
						role_arn = "arn:aws:iam::123456789012:role/role"
						s3_output_location = "s3://mybucket"
						workgroup = "workgroup"
					}
				}
			}
			`, sourceName, athenaDatasource),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("sifflet_source_v2.test", "name", fmt.Sprintf("%s-athena", sourceName)),
					resource.TestCheckResourceAttr("sifflet_source_v2.test", "parameters.source_type", "athena"),
					resource.TestCheckResourceAttr("sifflet_source_v2.test", "parameters.athena.datasource", athenaDatasource),
				),
			},
			{
				Config: baseConfig(credName) + fmt.Sprintf(`
			resource "sifflet_source_v2" "test" {
				name = "%s-databricks"
				parameters = {
					databricks = {
						host = "%s"
						http_path = "http_path"
						port = 32
						credentials = sifflet_credentials.test.name
					}
				}
			}
			`, sourceName, host),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("sifflet_source_v2.test", "name", fmt.Sprintf("%s-databricks", sourceName)),
					resource.TestCheckResourceAttr("sifflet_source_v2.test", "parameters.source_type", "databricks"),
					resource.TestCheckResourceAttr("sifflet_source_v2.test", "parameters.databricks.host", host),
				),
			},
			{
				Config: baseConfig(credName) + fmt.Sprintf(`
			resource "sifflet_source_v2" "test" {
				name = "%s-dbt-cloud"
				parameters = {
					dbtcloud = {
						account_id = "%s"
						base_url = "base_url"
						credentials = sifflet_credentials.test.name
					}
				}
			}
			`, sourceName, accountId),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("sifflet_source_v2.test", "name", fmt.Sprintf("%s-dbt-cloud", sourceName)),
					resource.TestCheckResourceAttr("sifflet_source_v2.test", "parameters.source_type", "dbtcloud"),
					resource.TestCheckResourceAttr("sifflet_source_v2.test", "parameters.dbtcloud.account_id", accountId),
				),
			},
			{
				Config: baseConfig(credName) + fmt.Sprintf(`
			resource "sifflet_source_v2" "test" {
				name = "%s-fivetran"
				parameters = {
				    fivetran	 = {
						credentials = sifflet_credentials.test.name
					}
				}
			}
			`, sourceName),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("sifflet_source_v2.test", "name", fmt.Sprintf("%s-fivetran", sourceName)),
					resource.TestCheckResourceAttr("sifflet_source_v2.test", "parameters.source_type", "fivetran"),
					resource.TestCheckResourceAttr("sifflet_source_v2.test", "parameters.fivetran.host", "https://api.fivetran.com"),
				),
			},
			{
				Config: baseConfig(credName) + fmt.Sprintf(`
			resource "sifflet_source_v2" "test" {
				name = "%s-looker-1"
				parameters = {
					looker = {
					    credentials = sifflet_credentials.test.name
						host = "%s"
						git_connections = [{
							auth_type = "HTTP_AUTHORIZATION_HEADER"
							branch = "branch"
							secret_id = sifflet_credentials.test.name
							url = "url"
						}]
					}
				}
			}
			`, sourceName, host),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("sifflet_source_v2.test", "name", fmt.Sprintf("%s-looker-1", sourceName)),
					resource.TestCheckResourceAttr("sifflet_source_v2.test", "parameters.source_type", "looker"),
					resource.TestCheckResourceAttr("sifflet_source_v2.test", "parameters.looker.host", host),
					resource.TestCheckResourceAttr("sifflet_source_v2.test", "parameters.looker.git_connections.#", "1"),
					resource.TestCheckResourceAttr("sifflet_source_v2.test", "parameters.looker.git_connections.0.url", "url"),
				),
			},
			{
				Config: baseConfig(credName) + fmt.Sprintf(`
			resource "sifflet_source_v2" "test" {
				name = "%s-looker-2"
				parameters = {
					looker = {
					    credentials = sifflet_credentials.test.name
						host = "%s"
						git_connections = [{
							auth_type = "HTTP_AUTHORIZATION_HEADER"
							secret_id = sifflet_credentials.test.name
							url = "url"
						}]
					}
				}
			}
			`, sourceName, host),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("sifflet_source_v2.test", "name", fmt.Sprintf("%s-looker-2", sourceName)),
					resource.TestCheckResourceAttr("sifflet_source_v2.test", "parameters.source_type", "looker"),
					resource.TestCheckResourceAttr("sifflet_source_v2.test", "parameters.looker.host", host),
					resource.TestCheckResourceAttr("sifflet_source_v2.test", "parameters.looker.git_connections.#", "1"),
					resource.TestCheckResourceAttr("sifflet_source_v2.test", "parameters.looker.git_connections.0.url", "url"),
				),
			},
			{
				Config: baseConfig(credName) + fmt.Sprintf(`
			resource "sifflet_source_v2" "test" {
				name = "%s-mssql"
				parameters = {
					mssql = {
						host = "%s"
						database = "database"
						port = 65000
						ssl = false
						credentials = sifflet_credentials.test.name
					}
				}
			}
			`, sourceName, host),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("sifflet_source_v2.test", "name", fmt.Sprintf("%s-mssql", sourceName)),
					resource.TestCheckResourceAttr("sifflet_source_v2.test", "parameters.source_type", "mssql"),
					resource.TestCheckResourceAttr("sifflet_source_v2.test", "parameters.mssql.host", host),
					resource.TestCheckResourceAttr("sifflet_source_v2.test", "parameters.mssql.ssl", "false"),
				),
			},
			{
				Config: baseConfig(credName) + fmt.Sprintf(`
			resource "sifflet_source_v2" "test" {
				name = "%s-mysql"
				parameters = {
					mysql = {
						host = "%s"
						database = "database"
						port = 65000
						mysql_tls_version = "TLS_V_1_2"
						credentials = sifflet_credentials.test.name
					}
				}
			}
			`, sourceName, host),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("sifflet_source_v2.test", "name", fmt.Sprintf("%s-mysql", sourceName)),
					resource.TestCheckResourceAttr("sifflet_source_v2.test", "parameters.source_type", "mysql"),
					resource.TestCheckResourceAttr("sifflet_source_v2.test", "parameters.mysql.host", host),
				),
			},
			{
				Config: baseConfig(credName) + fmt.Sprintf(`
			resource "sifflet_source_v2" "test" {
				name = "%s-oracle"
				parameters = {
					oracle = {
						host = "%s"
						database = "database"
						port = 65000
						credentials = sifflet_credentials.test.name
					}
				}
			}
			`, sourceName, host),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("sifflet_source_v2.test", "name", fmt.Sprintf("%s-oracle", sourceName)),
					resource.TestCheckResourceAttr("sifflet_source_v2.test", "parameters.source_type", "oracle"),
					resource.TestCheckResourceAttr("sifflet_source_v2.test", "parameters.oracle.host", host),
				),
			},
			{
				Config: baseConfig(credName) + fmt.Sprintf(`
			resource "sifflet_source_v2" "test" {
				name = "%s-postgresql"
				parameters = {
					postgresql = {
						host = "%s"
						database = "database"
						port = 65000
						credentials = sifflet_credentials.test.name
					}
				}
			}
			`, sourceName, host),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("sifflet_source_v2.test", "name", fmt.Sprintf("%s-postgresql", sourceName)),
					resource.TestCheckResourceAttr("sifflet_source_v2.test", "parameters.source_type", "postgresql"),
					resource.TestCheckResourceAttr("sifflet_source_v2.test", "parameters.postgresql.host", host),
				),
			},
			{
				Config: baseConfig(credName) + fmt.Sprintf(`
			resource "sifflet_source_v2" "test" {
				name = "%s-power-bi"
				parameters = {
					power_bi = {
						client_id = "%s"
						tenant_id = "tenant_id"
						credentials = sifflet_credentials.test.name
					}
				}
			}
			`, sourceName, clientId),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("sifflet_source_v2.test", "name", fmt.Sprintf("%s-power-bi", sourceName)),
					resource.TestCheckResourceAttr("sifflet_source_v2.test", "parameters.source_type", "power_bi"),
					resource.TestCheckResourceAttr("sifflet_source_v2.test", "parameters.power_bi.client_id", clientId),
				),
			},
			{
				Config: baseConfig(credName) + fmt.Sprintf(`
			resource "sifflet_source_v2" "test" {
				name = "%s-quicksight"
				parameters = {
					quicksight = {
						account_id = "%s"
						aws_region = "eu-west-1"
						role_arn = "arn:aws:iam::123456789012:role/role"
					}
				}
			}
			`, sourceName, accountId),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("sifflet_source_v2.test", "name", fmt.Sprintf("%s-quicksight", sourceName)),
					resource.TestCheckResourceAttr("sifflet_source_v2.test", "parameters.source_type", "quicksight"),
					resource.TestCheckResourceAttr("sifflet_source_v2.test", "parameters.quicksight.account_id", accountId),
				),
			},
			{
				Config: baseConfig(credName) + fmt.Sprintf(`
			resource "sifflet_source_v2" "test" {
				name = "%s-redshift"
				parameters = {
					redshift = {
						default_database = "dev"
						host = "%s"
						port = 65000
						credentials = sifflet_credentials.test.name
					}
				}
			}
			`, sourceName, host),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("sifflet_source_v2.test", "name", fmt.Sprintf("%s-redshift", sourceName)),
					resource.TestCheckResourceAttr("sifflet_source_v2.test", "parameters.source_type", "redshift"),
					resource.TestCheckResourceAttr("sifflet_source_v2.test", "parameters.redshift.default_database", "dev"),
					resource.TestCheckResourceAttr("sifflet_source_v2.test", "parameters.redshift.host", host),
					resource.TestCheckResourceAttr("sifflet_source_v2.test", "parameters.redshift.ssl", "true"),
				),
			},
			{
				// Switch the Redshift source from password authentication to IAM authentication (in-place update)
				Config: baseConfig(credName) + fmt.Sprintf(`
			resource "sifflet_source_v2" "test" {
				name = "%s-redshift"
				parameters = {
					redshift = {
						default_database = "dev"
						host = "%s"
						port = 65000
						role_arn = "arn:aws:iam::123456789012:role/role"
						region = "eu-west-1"
						workgroup_name = "default-workgroup"
					}
				}
			}
			`, sourceName, host),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("sifflet_source_v2.test", "parameters.source_type", "redshift"),
					resource.TestCheckNoResourceAttr("sifflet_source_v2.test", "parameters.redshift.credentials"),
					resource.TestCheckResourceAttr("sifflet_source_v2.test", "parameters.redshift.role_arn", "arn:aws:iam::123456789012:role/role"),
					resource.TestCheckResourceAttr("sifflet_source_v2.test", "parameters.redshift.region", "eu-west-1"),
					resource.TestCheckResourceAttr("sifflet_source_v2.test", "parameters.redshift.workgroup_name", "default-workgroup"),
				),
			},
			{
				Config: baseConfig(credName) + fmt.Sprintf(`
			resource "sifflet_source_v2" "test" {
				name = "%s-snowflake"
				parameters = {
					snowflake = {
						account_identifier = "%s"
						warehouse = "warehouse"
				        credentials = sifflet_credentials.test.name
					}
				}
			}
			`, sourceName, accountIdentifier),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("sifflet_source_v2.test", "name", fmt.Sprintf("%s-snowflake", sourceName)),
					resource.TestCheckResourceAttr("sifflet_source_v2.test", "parameters.source_type", "snowflake"),
					resource.TestCheckResourceAttr("sifflet_source_v2.test", "parameters.snowflake.account_identifier", accountIdentifier),
				),
			},
			{
				Config: baseConfig(credName) + fmt.Sprintf(`
			resource "sifflet_source_v2" "test" {
				name = "%s-synapse"
				parameters = {
					synapse = {
						host = "%s"
						port = 65000
						credentials = sifflet_credentials.test.name
					}
				}
			}
			`, sourceName, host),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("sifflet_source_v2.test", "name", fmt.Sprintf("%s-synapse", sourceName)),
					resource.TestCheckResourceAttr("sifflet_source_v2.test", "parameters.source_type", "synapse"),
					resource.TestCheckResourceAttr("sifflet_source_v2.test", "parameters.synapse.host", host),
				),
			},
			{
				Config: baseConfig(credName) + fmt.Sprintf(`
			resource "sifflet_source_v2" "test" {
				name = "%s-tableau-1"
				parameters = {
					tableau = {
						host = "%s"
						credentials = sifflet_credentials.test.name
					}
				}
			}
			`, sourceName, host),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("sifflet_source_v2.test", "name", fmt.Sprintf("%s-tableau-1", sourceName)),
					resource.TestCheckResourceAttr("sifflet_source_v2.test", "parameters.source_type", "tableau"),
					resource.TestCheckResourceAttr("sifflet_source_v2.test", "parameters.tableau.host", host),
				),
			},
			{
				Config: baseConfig(credName) + fmt.Sprintf(`
			resource "sifflet_source_v2" "test" {
				name = "%s-tableau-2"
				parameters = {
					tableau = {
						host = "%s"
						site = "something"
						credentials = sifflet_credentials.test.name
					}
				}
			}
			`, sourceName, host),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("sifflet_source_v2.test", "name", fmt.Sprintf("%s-tableau-2", sourceName)),
					resource.TestCheckResourceAttr("sifflet_source_v2.test", "parameters.source_type", "tableau"),
					resource.TestCheckResourceAttr("sifflet_source_v2.test", "parameters.tableau.host", host),
					resource.TestCheckResourceAttr("sifflet_source_v2.test", "parameters.tableau.site", "something"),
				),
			},
		},
	})
}

func TestAccSourceV2Timeout(t *testing.T) {
	sourceName := randomSourceName()
	host := providertests.RandomName()
	credName := providertests.RandomCredentialsName()

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: provider.TestAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: baseConfig(credName) + fmt.Sprintf(`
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
						timeouts = {
							create = "1ms"  # Extremely short timeout to trigger timeout behavior
							read = "1ms"
							update = "1ms"
							delete = "1ms"
						}
					}
					`, sourceName, host),
				ExpectError: regexp.MustCompile("context deadline exceeded|timeout"),
			},
		},
	})
}

func mysqlSourceConfig(credName string, sourceName string, hostId string, schedule string) string {
	scheduleAttr := ""
	if schedule != "" {
		scheduleAttr = fmt.Sprintf("schedule = %q", schedule)
	}
	return baseConfig(credName) + fmt.Sprintf(`
		resource "sifflet_source_v2" "test" {
			name = "%s"
			parameters = {
				mysql = {
					host = "%s"
					port = "3306"
					database = "database"
					mysql_tls_version = "TLS_V_1_2"
					credentials = sifflet_credentials.test.name
					%s
				}
			}
		}
		`, sourceName, hostId, scheduleAttr)
}

// A source deleted outside of Terraform must be planned for re-creation, instead of failing every plan.
func TestAccSourceV2DeletedOutOfBand(t *testing.T) {
	sourceName := randomSourceName()
	hostId := providertests.RandomName()
	credName := providertests.RandomCredentialsName()
	config := mysqlSourceConfig(credName, sourceName, hostId, "")

	var sourceId string

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: provider.TestAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: resource.TestCheckResourceAttrWith("sifflet_source_v2.test", "id", func(value string) error {
					sourceId = value
					return nil
				}),
			},
			{
				PreConfig: func() {
					ctx := context.Background()
					client, err := providertests.ClientForTests(ctx)
					if err != nil {
						t.Fatalf("Error creating HTTP client: %s", err)
					}
					id, err := uuid.Parse(sourceId)
					if err != nil {
						t.Fatalf("Error parsing source id %q: %s", sourceId, err)
					}
					res, err := client.PublicDeleteSourceV2WithResponse(ctx, id)
					if err != nil {
						t.Fatalf("Error deleting source: %s", err)
					}
					if res.StatusCode() != http.StatusNoContent {
						t.Fatalf("Error deleting source: status code %d", res.StatusCode())
					}
				},
				Config: config,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("sifflet_source_v2.test", plancheck.ResourceActionCreate),
					},
				},
				Check: resource.TestCheckResourceAttrWith("sifflet_source_v2.test", "id", func(value string) error {
					if value == sourceId {
						return fmt.Errorf("expected a new source id, got the deleted one (%s)", value)
					}
					return nil
				}),
			},
		},
	})
}

// Removing the schedule from the configuration must unschedule the source.
func TestAccSourceV2ScheduleRemoval(t *testing.T) {
	sourceName := randomSourceName()
	hostId := providertests.RandomName()
	credName := providertests.RandomCredentialsName()

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: provider.TestAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: mysqlSourceConfig(credName, sourceName, hostId, "@daily"),
				Check: resource.TestCheckResourceAttr(
					"sifflet_source_v2.test", "parameters.mysql.schedule", "@daily",
				),
			},
			{
				Config: mysqlSourceConfig(credName, sourceName, hostId, ""),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("sifflet_source_v2.test", plancheck.ResourceActionUpdate),
					},
					// The refresh after apply must not bring the schedule back.
					PostApplyPostRefresh: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
				Check: resource.TestCheckNoResourceAttr(
					"sifflet_source_v2.test", "parameters.mysql.schedule",
				),
			},
		},
	})
}
