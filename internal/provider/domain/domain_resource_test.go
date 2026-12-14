package domain_test

import (
	"fmt"
	"regexp"
	sifflet "terraform-provider-sifflet/internal/client"
	"terraform-provider-sifflet/internal/provider"
	"terraform-provider-sifflet/internal/provider/providertests"
	"testing"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func TestAccSourceInvalidConfig(t *testing.T) {
	domainName := providertests.RandomName()

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: provider.TestAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				// No static or dynamic content definition provided
				Config: providertests.ProviderConfig() + fmt.Sprintf(`
					resource "sifflet_domain" "test" {
						name = "%s"
					}
				`, domainName),
				ExpectError: regexp.MustCompile("Exactly one of these attributes must be configured:\n.*dynamic_content_definition,static_content_definition"),
			},
			{
				// Both static and dynamic content definition provided
				Config: providertests.ProviderConfig() + fmt.Sprintf(`
					resource "sifflet_domain" "test" {
						name = "%s"
						dynamic_content_definition = {
							logical_operator = "AND"
							conditions = []
						}
						static_content_definition = {
							asset_uris = []
						}
					}
				`, domainName),
				ExpectError: regexp.MustCompile("Exactly one of these attributes must be configured:\n.*dynamic_content_definition,static_content_definition"),
			},
			{
				// Static content definition provided but empty
				Config: providertests.ProviderConfig() + fmt.Sprintf(`
					resource "sifflet_domain" "test" {
						name = "%s"
						static_content_definition = {
							asset_uris = []
						}
					}
				`, domainName),
				ExpectError: regexp.MustCompile("Attribute static_content_definition.asset_uris set must contain at least 1\nelements, got: 0"),
			},
			{
				// Dynamic content definition provided but empty
				Config: providertests.ProviderConfig() + fmt.Sprintf(`
					resource "sifflet_domain" "test" {
						name = "%s"
						dynamic_content_definition = {
							logical_operator = "AND"
							conditions = []
						}
					}
				`, domainName),
				ExpectError: regexp.MustCompile("Attribute dynamic_content_definition.conditions list must contain at least 1\nelements, got: 0"),
			},
			{
				// No tags or schema URIs specified in dynamic content condition
				Config: providertests.ProviderConfig() + fmt.Sprintf(`
					resource "sifflet_domain" "test" {
						name = "%s"
						dynamic_content_definition = {
							logical_operator = "AND"
							conditions = [{
								logical_operator = "IS"
							}]
						}
					}
				`, domainName),
				ExpectError: regexp.MustCompile(`No attribute specified when one \(and only one\) of
.*dynamic_content_definition.conditions\[0\].tags.<.schema_uris,dynamic_content_definition.conditions\[0\].tags.*
is required`),
			},
			{
				// Both tags and schema URIs specified in dynamic content condition
				Config: providertests.ProviderConfig() + fmt.Sprintf(`
					resource "sifflet_domain" "test" {
						name = "%s"
						dynamic_content_definition = {
							logical_operator = "AND"
							conditions = [{
								logical_operator = "IS"
								schema_uris = []
								tags = []
							}]
						}
					}
				`, domainName),
				ExpectError: regexp.MustCompile(`2 attributes specified when one \(and only one\) of
.*dynamic_content_definition.conditions\[0\].tags.<.schema_uris,dynamic_content_definition.conditions\[0\].tags.*
is required`),
			},
			{
				// No name or id specified in tag condition
				Config: providertests.ProviderConfig() + fmt.Sprintf(`
					resource "sifflet_domain" "test" {
						name = "%s"
						dynamic_content_definition = {
							logical_operator = "AND"
							conditions = [{
								logical_operator = "IS"
								tags = [{
									kind = "SNOWFLAKE_EXTERNAL"
								}]
							}]
						}
					}
				`, domainName),
				ExpectError: regexp.MustCompile(`No attribute specified when one \(and only one\) of
.*dynamic_content_definition.conditions\[0\].tags\[0\].name.<.id,dynamic_content_definition.conditions\[0\].tags\[0\].name.*
is required`),
			},
			{
				// Both name and id specified in tag condition
				Config: providertests.ProviderConfig() + fmt.Sprintf(`
					resource "sifflet_domain" "test" {
						name = "%s"
						dynamic_content_definition = {
							logical_operator = "AND"
							conditions = [{
								logical_operator = "IS"
								tags = [{
									name = "SNOWFLAKE_EXTERNAL"
									id = "00000000-0000-0000-0000-000000000000"
								}]
							}]
						}
					}
				`, domainName),
				ExpectError: regexp.MustCompile(`2 attributes specified when one \(and only one\) of
.*dynamic_content_definition.conditions\[0\].tags\[0\].name.<.id,dynamic_content_definition.conditions\[0\].tags\[0\].name.*
is required`),
			},
			{
				// Both id and kind specified in tag condition
				Config: providertests.ProviderConfig() + fmt.Sprintf(`
					resource "sifflet_domain" "test" {
						name = "%s"
						dynamic_content_definition = {
							logical_operator = "AND"
							conditions = [{
								logical_operator = "IS"
								tags = [{
									kind = "SNOWFLAKE_EXTERNAL"
									id = "00000000-0000-0000-0000-000000000000"
								}]
							}]
						}
					}
				`, domainName),
				ExpectError: regexp.MustCompile(`Attribute "dynamic_content_definition.conditions\[0\].tags\[0\].id" cannot be
specified when "dynamic_content_definition.conditions\[0\].tags\[0\].kind" is
specified`),
			},
			{
				// Invalid logical operator used in dynamic content condition
				Config: providertests.ProviderConfig() + fmt.Sprintf(`
					resource "sifflet_domain" "test" {
						name = "%s"
						dynamic_content_definition = {
							logical_operator = "XOR"
							conditions = [{
								logical_operator = "IS"
								tags = [{
									kind = "SNOWFLAKE_EXTERNAL"
									name = "test"
								}]
							}]
						}
					}
				`, domainName),
				ExpectError: regexp.MustCompile(`Attribute dynamic_content_definition.logical_operator value must be one of:
\[\"AND\" \"OR\"\], got: \"XOR\"`),
			},
		},
	})
}
func TestAccDomainStaticContentDefinitionResource(t *testing.T) {
	ctx := t.Context()
	client, err := providertests.ClientForTests(ctx)
	if err != nil {
		t.Fatalf("Failed to create client: %v", err)
	}

	workspaceName := providertests.RandomName()
	assetUri := providertests.RandomGithubDeclaredAssetUri()
	assetDescription := "Created by Terraform provider tests"
	assetName := providertests.SessionPrefix() + " " + assetUri
	subTypeName := "TerraformTest"

	domainName := providertests.RandomName()

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			// Create the declared assets
			asset := sifflet.PublicDeclarativeAssetDto{
				Uri:         assetUri,
				Description: &assetDescription,
				Name:        &assetName,
				Type:        sifflet.Generic,
				SubType:     &subTypeName,
			}
			err := providertests.CreateDeclaredAssets(ctx, client, workspaceName, &[]sifflet.PublicDeclarativeAssetDto{asset})
			if err != nil {
				t.Fatalf("Failed to create declared assets: %v", err)
			}
		},
		ProtoV6ProviderFactories: provider.TestAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: providertests.ProviderConfig() + fmt.Sprintf(`
				data "sifflet_asset" "test" {
					uri = "%s"
				}

				resource "sifflet_domain" "test" {
					name = "%s"
					description = "Created by Terraform provider tests"
					static_content_definition = {
						asset_uris = [data.sifflet_asset.test.uri]
					}
				}
				`, assetUri, domainName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("sifflet_domain.test", "name", domainName),
					resource.TestCheckResourceAttr("sifflet_domain.test", "description", "Created by Terraform provider tests"),
					resource.TestCheckResourceAttr("sifflet_domain.test", "static_content_definition.asset_uris.0", assetUri),
				),
			},
			{
				ResourceName:                         "sifflet_domain.test",
				ImportState:                          true,
				ImportStateVerify:                    true,
				ImportStateVerifyIdentifierAttribute: "id",
			},
			{
				Config: providertests.ProviderConfig() + fmt.Sprintf(`
				data "sifflet_asset" "test" {
					uri = "%s"
				}

				resource "sifflet_domain" "test" {
					name = "%s-updated"
					description = "Created by Terraform provider tests - updated"
					static_content_definition = {
						asset_uris = [data.sifflet_asset.test.uri]
					}
				}
				`, assetUri, domainName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("sifflet_domain.test", "name", fmt.Sprintf("%s-updated", domainName)),
					resource.TestCheckResourceAttr("sifflet_domain.test", "description", "Created by Terraform provider tests - updated"),
					resource.TestCheckResourceAttr("sifflet_domain.test", "static_content_definition.asset_uris.0", assetUri),
				),
			},
		},
		CheckDestroy: func(s *terraform.State) error {
			// Delete the declared assets and all related resources
			err := providertests.DeleteDeclaredAssets(ctx, client, workspaceName)
			return err
		},
	})
}

func TestAccDomainDynamicContentDefinitionResource(t *testing.T) {
	ctx := t.Context()
	client, err := providertests.ClientForTests(ctx)
	if err != nil {
		t.Fatalf("Failed to create client: %v", err)
	}

	workspaceName := providertests.RandomName()
	assetUri := providertests.RandomGithubDeclaredAssetUri()
	assetDescription := "Created by Terraform provider tests"
	assetName := providertests.SessionPrefix() + " " + assetUri
	subTypeName := "TerraformTest"

	domainName := providertests.RandomName()

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			// Create the declared assets
			asset := sifflet.PublicDeclarativeAssetDto{
				Uri:         assetUri,
				Description: &assetDescription,
				Name:        &assetName,
				Type:        sifflet.Generic,
				SubType:     &subTypeName,
			}
			err := providertests.CreateDeclaredAssets(ctx, client, workspaceName, &[]sifflet.PublicDeclarativeAssetDto{asset})
			if err != nil {
				t.Fatalf("Failed to create declared assets: %v", err)
			}
		},
		ProtoV6ProviderFactories: provider.TestAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: providertests.ProviderConfig() + fmt.Sprintf(`
				resource "sifflet_domain" "test" {
					name = "%s"
					description = "Created by Terraform provider tests"
					dynamic_content_definition = {
						logical_operator = "AND"
						conditions = [{
							logical_operator = "IS"
							schema_uris = ["github://github.com/%s"]
						}]
					}
				}
				`, domainName, providertests.SessionPrefix()),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("sifflet_domain.test", "name", domainName),
					resource.TestCheckResourceAttr("sifflet_domain.test", "description", "Created by Terraform provider tests"),
					resource.TestCheckResourceAttr("sifflet_domain.test", "dynamic_content_definition.logical_operator", "AND"),
					resource.TestCheckResourceAttr("sifflet_domain.test", "dynamic_content_definition.conditions.0.logical_operator", "IS"),
					resource.TestCheckResourceAttr("sifflet_domain.test", "dynamic_content_definition.conditions.0.schema_uris.0", fmt.Sprintf("github://github.com/%s", providertests.SessionPrefix())),
					resource.TestCheckNoResourceAttr("sifflet_domain.test", "dynamic_content_definition.conditions.0.tags"),
					resource.TestCheckNoResourceAttr("sifflet_domain.test", "static_content_definition"),
				),
			},
			{
				Config: providertests.ProviderConfig() + fmt.Sprintf(`
				resource "sifflet_domain" "test" {
					name = "%s"
					description = "Created by Terraform provider tests"
					dynamic_content_definition = {
						logical_operator = "AND"
						conditions = [{
							logical_operator = "IS"
							schema_uris = ["github://github.com/%s"]
						},
						{
							logical_operator = "IS"
							tags = [{
								kind = "SNOWFLAKE_EXTERNAL"
								name = "test"
							}]
						}]
					}
				}
				`, domainName, providertests.SessionPrefix()),
				ExpectError: regexp.MustCompile(`HTTP status code: 400 \(Bad\s+Request\)\.\s+Details:\s+Tag\s+not\s+found`),
			},
		},
		CheckDestroy: func(s *terraform.State) error {
			// Delete the declared assets and all related resources
			err := providertests.DeleteDeclaredAssets(ctx, client, workspaceName)
			return err
		},
	})
}

// A domain deleted outside of Terraform must be planned for re-creation, instead of failing every plan.
func TestAccDomainDeletedOutOfBand(t *testing.T) {
	ctx := t.Context()
	client, err := providertests.ClientForTests(ctx)
	if err != nil {
		t.Fatalf("Failed to create client: %v", err)
	}

	workspaceName := providertests.RandomName()
	assetUri := providertests.RandomGithubDeclaredAssetUri()
	assetDescription := "Created by Terraform provider tests"
	assetName := providertests.SessionPrefix() + " " + assetUri
	subTypeName := "TerraformTest"

	domainName := providertests.RandomName()
	config := providertests.ProviderConfig() + fmt.Sprintf(`
		resource "sifflet_domain" "test" {
			name = "%s"
			description = "Created by Terraform provider tests"
			dynamic_content_definition = {
				logical_operator = "AND"
				conditions = [{
					logical_operator = "IS"
					schema_uris = ["github://github.com/%s"]
				}]
			}
		}
	`, domainName, providertests.SessionPrefix())

	var domainId string

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			// The dynamic content definition must match an existing GitHub subsource: declare an asset to create it.
			asset := sifflet.PublicDeclarativeAssetDto{
				Uri:         assetUri,
				Description: &assetDescription,
				Name:        &assetName,
				Type:        sifflet.Generic,
				SubType:     &subTypeName,
			}
			err := providertests.CreateDeclaredAssets(ctx, client, workspaceName, &[]sifflet.PublicDeclarativeAssetDto{asset})
			if err != nil {
				t.Fatalf("Failed to create declared assets: %v", err)
			}
		},
		ProtoV6ProviderFactories: provider.TestAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: resource.TestCheckResourceAttrWith("sifflet_domain.test", "id", func(value string) error {
					domainId = value
					return nil
				}),
			},
			{
				PreConfig: func() {
					id, err := uuid.Parse(domainId)
					if err != nil {
						t.Fatalf("Error parsing domain id %q: %s", domainId, err)
					}
					res, err := client.PublicDeleteDomainWithResponse(ctx, id)
					if err != nil {
						t.Fatalf("Error deleting domain: %s", err)
					}
					if res.StatusCode() < 200 || res.StatusCode() > 299 {
						t.Fatalf("Error deleting domain: status code %d", res.StatusCode())
					}
				},
				Config: config,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("sifflet_domain.test", plancheck.ResourceActionCreate),
					},
				},
				Check: resource.TestCheckResourceAttrWith("sifflet_domain.test", "id", func(value string) error {
					if value == domainId {
						return fmt.Errorf("expected a new domain id, got the deleted one (%s)", value)
					}
					return nil
				}),
			},
		},
		CheckDestroy: func(s *terraform.State) error {
			// Delete the declared assets and all related resources
			err := providertests.DeleteDeclaredAssets(ctx, client, workspaceName)
			return err
		},
	})
}
