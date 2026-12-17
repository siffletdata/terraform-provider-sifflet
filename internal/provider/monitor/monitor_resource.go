package monitor

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"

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
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                = &monitorResource{}
	_ resource.ResourceWithConfigure   = &monitorResource{}
	_ resource.ResourceWithImportState = &monitorResource{}
	_ resource.ResourceWithModifyPlan  = &monitorResource{}
)

type monitorResource struct {
	crud.Resource[monitorModel]
}

func newMonitorResource() resource.Resource {
	return &monitorResource{crud.NewResource(crud.ResourceDefinition[monitorModel]{
		TypeName:          "monitor",
		Schema:            MonitorResourceSchema,
		CreateInSifflet:   createMonitor,
		ReadFromSifflet:   readMonitor,
		UpdateInSifflet:   updateMonitor,
		DeleteFromSifflet: deleteMonitor,
	})}
}

// The requests and responses of the monitor API are sent and read as raw JSON, built by the mapper package
// (see model.go), rather than through the types of the generated client.
const jsonContentType = "application/json"

func MonitorResourceSchema(ctx context.Context) schema.Schema {
	attributes := map[string]schema.Attribute{
		"id": schema.StringAttribute{
			Description: "The ID of the monitor.",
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
	}
	for name, node := range monitorAttributes {
		attributes[name] = node.SchemaAttribute()
	}

	return schema.Schema{
		Description: "A Sifflet monitor.",
		MarkdownDescription: `A Sifflet monitor. A monitor checks the quality of one or several datasets, and raises incidents when it finds anomalies.

The kind of monitor (volume, freshness, nulls, SQL query...) is chosen by setting one of the nested attributes of ` + "`parameters`" + `.

Datasets can be referenced by ID or by URI. The API needs the list of all the datasets used by the monitor, in ` + "`datasets`" + `: it defaults to the datasets referenced in the parameters and in the joins, so it only needs to be set when the parameters don't reference the monitored dataset (e.g. for a ` + "`volume`" + ` monitor).

~> The whole configuration of the monitor is managed by Terraform: any optional attributes that is omitted (muting, notifications, tags...) will be set to their default value on each apply, including when they were edited outside of Terraform.

~> Deleting a monitor deletes its history (runs, datapoints, incidents...), and so does replacing it, e.g. when changing its kind: the new monitor starts without history.`,
		Attributes: attributes,
	}
}

// ModifyPlan sets the computed attributes that depend on the configuration, so that users see them in the
// plan before the monitor is created: datasets when it's omitted, and parameters.kind.
func (r monitorResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		// The resource is planned for destruction.
		return
	}

	var plan monitorModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	var configDatasets types.Set
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("datasets"), &configDatasets)...)
	if resp.Diagnostics.HasError() {
		return
	}

	datasets, diags := planDatasets(ctx, configDatasets, plan)
	resp.Diagnostics.Append(diags...)
	resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("datasets"), datasets)...)

	kind, ok := parameters.SelectedVariant(ctx, plan.Parameters)
	if !ok {
		// The kind may still be unknown at that point, for instance if dynamic blocks are used.
		return
	}
	resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("parameters").AtName("kind"), kind)...)
}

func createMonitor(ctx context.Context, clients *apiclients.HttpClients, plan monitorModel) (monitorModel, diag.Diagnostics) {
	requestBody, diags := plan.requestBody(ctx)
	if diags.HasError() {
		return monitorModel{}, diags
	}

	monitor, _, ds := apicall.Do[json.RawMessage](ctx, "Unable to create monitor",
		func() (*http.Response, error) {
			return clients.Client.PublicCreateMonitorV2WithBody(ctx, jsonContentType, bytes.NewReader(requestBody))
		})
	diags.Append(ds...)
	if diags.HasError() {
		return monitorModel{}, diags
	}

	newState, ds := monitorModelFromResponse(ctx, monitor, plan)
	diags.Append(ds...)
	return newState, diags
}

func readMonitor(ctx context.Context, clients *apiclients.HttpClients, state monitorModel) (monitorModel, bool, diag.Diagnostics) {
	id, diags := state.ModelId()
	if diags.HasError() {
		return monitorModel{}, true, diags
	}

	monitor, status, ds := apicall.Do[json.RawMessage](ctx, "Unable to read monitor",
		func() (*http.Response, error) { return clients.Client.PublicGetMonitorV2(ctx, id) })
	if status == http.StatusNotFound {
		// The monitor was deleted outside of Terraform: remove it from the state so that it's planned for re-creation.
		return monitorModel{}, false, diags
	}
	diags.Append(ds...)
	if diags.HasError() {
		return monitorModel{}, true, diags
	}

	newState, ds := monitorModelFromResponse(ctx, monitor, state)
	diags.Append(ds...)
	return newState, true, diags
}

func updateMonitor(ctx context.Context, clients *apiclients.HttpClients, plan monitorModel) (monitorModel, diag.Diagnostics) {
	id, diags := plan.ModelId()
	if diags.HasError() {
		return monitorModel{}, diags
	}

	requestBody, ds := plan.requestBody(ctx)
	diags.Append(ds...)
	if diags.HasError() {
		return monitorModel{}, diags
	}

	monitor, _, ds := apicall.Do[json.RawMessage](ctx, "Unable to update monitor",
		func() (*http.Response, error) {
			return clients.Client.PublicUpdateMonitorV2WithBody(ctx, id, jsonContentType, bytes.NewReader(requestBody))
		})
	diags.Append(ds...)
	if diags.HasError() {
		return monitorModel{}, diags
	}

	newState, ds := monitorModelFromResponse(ctx, monitor, plan)
	diags.Append(ds...)
	return newState, diags
}

func deleteMonitor(ctx context.Context, clients *apiclients.HttpClients, state monitorModel) diag.Diagnostics {
	id, diags := state.ModelId()
	if diags.HasError() {
		return diags
	}

	_, ds := apicall.DoNoContent(ctx, "Unable to delete monitor",
		func() (*http.Response, error) { return clients.Client.PublicDeleteMonitorV2(ctx, id) })
	diags.Append(ds...)
	return diags
}
