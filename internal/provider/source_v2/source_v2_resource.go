package source_v2

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"terraform-provider-sifflet/internal/apicall"
	"terraform-provider-sifflet/internal/apiclients"
	"terraform-provider-sifflet/internal/crud"

	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
)

var (
	_ resource.Resource                = &sourceV2Resource{}
	_ resource.ResourceWithConfigure   = &sourceV2Resource{}
	_ resource.ResourceWithImportState = &sourceV2Resource{}
	_ resource.ResourceWithModifyPlan  = &sourceV2Resource{}
)

// ModifyPlan sets the computed source_type attribute based on the parameters
// This allows users to see the detected source type in terraform plan output
// before the resource is created or updated.
func (r sourceV2Resource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		// If the request is planned for destruction, do nothing.
		return
	}

	var plan sourceV2Model
	diags := req.Plan.Get(ctx, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	sourceType, ok := parameters.SelectedVariant(ctx, plan.Parameters)
	if !ok {
		// not adding an error diagnostic here (the source type may still be unknown at that point, for instance if dynamic blocks are used).
		return
	}

	diags = resp.Plan.SetAttribute(ctx, path.Root("parameters").AtName("source_type"), sourceType)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
}

func newSourceV2Resource() resource.Resource {
	return &sourceV2Resource{crud.NewResource(crud.ResourceDefinition[sourceV2Model]{
		TypeName:          "source_v2",
		Schema:            SourceV2ResourceSchema,
		CreateInSifflet:   createSourceV2,
		ReadFromSifflet:   readSourceV2,
		UpdateInSifflet:   updateSourceV2,
		DeleteFromSifflet: deleteSourceV2,
	})}
}

// The requests and responses of the source API are sent and read as raw JSON, built by the mapper package
// (see model.go), rather than through the types of the generated client.
const jsonContentType = "application/json"

type sourceV2Resource struct {
	crud.Resource[sourceV2Model]
}

func SourceV2ResourceSchema(ctx context.Context) schema.Schema {
	return schema.Schema{
		Description: "A Sifflet source.",
		MarkdownDescription: `A Sifflet source. A source is any system that's monitored by Sifflet.

The sifflet_source_v2 resource will create a source including all assets associated with that source, and discovery on future assets will be enabled (see "Subsources and asset selection" below). Configuring which assets are included and if discovery is enabled is only possible through the UI at the moment, and will be added later to the terraform provider.

## Metadata refreshes

Creating a source, and every update of a source, starts a metadata refresh of the source (also called a source run), which collects its assets. The resource doesn't wait for this refresh to finish. To wait for it, or to make sure the source has a recent successful metadata refresh, use the ` + "`sifflet_source_v2_metadata_refresh`" + ` resource.

## Subsources and asset selection

A metadata refresh collects the assets of each subsource of the source:

* For Athena, BigQuery, Databricks, dbt Cloud, Microsoft SQL Server, Oracle, PostgreSQL, Power BI, Redshift, Snowflake and Synapse sources, each metadata refresh starts by connecting to the source to list its databases, schemas, datasets, projects or workspaces (depending on the source type), which become its subsources.
  As this resource doesn't support asset selection yet, all of them are selected during the first metadata refresh. Later metadata refreshes automatically select new assets in already selected ones (for instance a new schema in a selected database), but not new top-level assets (for instance a new database): select them in the Sifflet UI.
* Sources of other types have a single subsource, built from the parameters of the source.

~> For the source types in the first group, if the first metadata refresh of the source can't list its assets (for instance because the credentials are invalid, or the source can't be reached), the source has no subsource: its metadata isn't collected, and its last run stays empty, as do the following ones until the listing succeeds. The Sifflet API doesn't report this error: check the source in the Sifflet UI. Use ` + "`sifflet_source_v2_metadata_refresh`" + ` to detect it (it then times out waiting for the metadata refresh to start).

~> Consider adding a ` + "`lifecycle { prevent_destroy = true }` to `sifflet_source_v2`" + ` resources once they are correctly configured. Deleting a source deletes all associated data, including monitors on that source.

~> When migrating from sifflet_source to sifflet_source_v2, keep in mind that multiple sifflet_source resources can correspond to a single sifflet_source_v2 resource. As such, we recommend removing the sifflet_source resources from your state, and importing the sifflet_source_v2 resources, by looking up their ID in the UI.
		`,
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "The ID of the source.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"timeouts": timeouts.Attributes(ctx, timeouts.Opts{
				Create: true,
				Read:   true,
				Update: true,
				Delete: true,
			}),
			"name": schema.StringAttribute{
				Description: "Source name.",
				Required:    true,
			},
			"parameters": parameters.SchemaAttribute(),
		},
	}

}

func createSourceV2(ctx context.Context, clients *apiclients.HttpClients, plan sourceV2Model) (sourceV2Model, diag.Diagnostics) {
	requestBody, diags := plan.requestBody(ctx)
	if diags.HasError() {
		return sourceV2Model{}, diags
	}

	// Credentials created shortly before the source (typically by a sifflet_credentials resource in the same
	// apply) may not be usable by the API yet: creating the source can then fail with "Failed to validate
	// credentials", even once the credentials can be read back. Retry on this error for a short time (as long as
	// sifflet_credentials waits for its credentials to be readable after creating them).
	var source json.RawMessage
	maxAttempts := 20
	for attempt := 1; ; attempt++ {
		dto, status, ds := apicall.Do[json.RawMessage](ctx, "Unable to create source",
			func() (*http.Response, error) {
				return clients.Client.PublicCreateSourceV2WithBody(ctx, jsonContentType, bytes.NewReader(requestBody))
			})
		credentialsNotUsableYet := status == http.StatusBadRequest && len(ds) > 0 &&
			strings.Contains(ds[0].Detail(), "Failed to validate credentials")
		if !credentialsNotUsableYet || attempt == maxAttempts {
			source = dto
			diags.Append(ds...)
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	if diags.HasError() {
		return sourceV2Model{}, diags
	}

	newState, ds := sourceV2ModelFromResponse(ctx, source, plan)
	diags.Append(ds...)
	return newState, diags
}

func readSourceV2(ctx context.Context, clients *apiclients.HttpClients, state sourceV2Model) (sourceV2Model, bool, diag.Diagnostics) {
	id, diags := state.ModelId()
	if diags.HasError() {
		return sourceV2Model{}, true, diags
	}

	source, status, ds := apicall.Do[json.RawMessage](ctx, "Unable to read source",
		func() (*http.Response, error) { return clients.Client.PublicGetSourceV2(ctx, id) })
	if status == http.StatusNotFound {
		// The source was deleted outside of Terraform: remove it from the state so that it's planned for re-creation.
		return sourceV2Model{}, false, diags
	}
	diags.Append(ds...)
	if diags.HasError() {
		return sourceV2Model{}, true, diags
	}

	newState, ds := sourceV2ModelFromResponse(ctx, source, state)
	diags.Append(ds...)
	return newState, true, diags
}

func updateSourceV2(ctx context.Context, clients *apiclients.HttpClients, plan sourceV2Model) (sourceV2Model, diag.Diagnostics) {
	id, diags := plan.ModelId()
	if diags.HasError() {
		return sourceV2Model{}, diags
	}

	requestBody, ds := plan.requestBody(ctx)
	diags.Append(ds...)
	if diags.HasError() {
		return sourceV2Model{}, diags
	}

	source, _, ds := apicall.Do[json.RawMessage](ctx, "Unable to update source",
		func() (*http.Response, error) {
			return clients.Client.PublicEditSourceV2WithBody(ctx, id, jsonContentType, bytes.NewReader(requestBody))
		})
	diags.Append(ds...)
	if diags.HasError() {
		return sourceV2Model{}, diags
	}

	newState, ds := sourceV2ModelFromResponse(ctx, source, plan)
	diags.Append(ds...)
	return newState, diags
}

func deleteSourceV2(ctx context.Context, clients *apiclients.HttpClients, state sourceV2Model) diag.Diagnostics {
	id, diags := state.ModelId()
	if diags.HasError() {
		return diags
	}

	_, ds := apicall.DoNoContent(ctx, "Unable to delete source",
		func() (*http.Response, error) { return clients.Client.PublicDeleteSourceV2(ctx, id) })
	diags.Append(ds...)
	return diags
}
