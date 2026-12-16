package source_v2

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"terraform-provider-sifflet/internal/apicall"
	"terraform-provider-sifflet/internal/apiclients"
	sifflet "terraform-provider-sifflet/internal/client"
	"terraform-provider-sifflet/internal/crud"

	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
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

	// The API fails with an internal error when testing the connection to these sources, which don't connect to
	// anything: report a clear error instead.
	if plan.TestConnection.ValueBool() && sourceType == "dbt" {
		resp.Diagnostics.AddAttributeError(path.Root("test_connection"), "Connection test not supported",
			"Sifflet can't test the connection to dbt sources, as they don't connect to any system: remove test_connection, or set it to false.")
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
		// Testing the connection to the source (test_connection) can take a few minutes.
		DefaultCreateTimeout: sourceV2DefaultCreateUpdateTimeout,
		DefaultUpdateTimeout: sourceV2DefaultCreateUpdateTimeout,
	})}
}

// The requests and responses of the source API are sent and read as raw JSON, built by the mapper package
// (see model.go), rather than through the types of the generated client.
const jsonContentType = "application/json"

const sourceV2DefaultCreateUpdateTimeout = 10 * time.Minute

type sourceV2Resource struct {
	crud.Resource[sourceV2Model]
}

func SourceV2ResourceSchema(ctx context.Context) schema.Schema {
	return schema.Schema{
		Description: "A Sifflet source.",
		MarkdownDescription: `A Sifflet source. A source is any system that's monitored by Sifflet.

## Metadata refreshes

Creating a source, and every update of a source, starts a metadata refresh of the source (also called a source run), which collects its assets. The resource doesn't wait for this refresh to finish. To wait for it, or to make sure the source has a recent successful metadata refresh, use the ` + "`sifflet_source_v2_metadata_refresh`" + ` resource.

## Data scope

When a source is created, its first metadata refresh loads the list of assets of the source (for example, its databases or schemas), and includes all of them in the data scope of the source, with automatic discovery of new schemas enabled ("Automatically include new schemas"). To change the data scope, edit the source in the Sifflet UI.

~> If the first metadata refresh can't load the list of assets of the source (for example, because the credentials are invalid), the data scope stays empty and no metadata is collected. The Sifflet API doesn't report this error: check the **Source Details** of the source, in **Integrations > Sources** in the Sifflet UI.

To avoid this, set ` + "`test_connection = true`" + `: the source is then created or updated only if Sifflet can load its list of assets and connect to it (see the ` + "`test_connection`" + ` attribute).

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
			"test_connection": schema.BoolAttribute{
				MarkdownDescription: "Whether to test the connection to the source before creating or updating it. Defaults to false.\n\n" +
					"When true, Sifflet loads the list of assets of the source (for example, its databases or schemas) and checks that it can connect to the source " +
					"and read its metadata, as the **Test** button of the Sifflet UI does. If the test fails, the source isn't created or updated, and the error " +
					"messages of the test are reported. Warnings of the test are reported as Terraform warnings.\n\n" +
					"The test checks the permissions of the credentials on one of the assets of the source only (for example, one schema). " +
					"It can take a few minutes. Not supported for dbt sources.\n\n" +
					"Changing this attribute alone updates the source, which starts a metadata refresh.",
				Optional: true,
				Computed: true,
				Default:  booldefault.StaticBool(false),
			},
		},
	}

}

func createSourceV2(ctx context.Context, clients *apiclients.HttpClients, plan sourceV2Model) (sourceV2Model, diag.Diagnostics) {
	requestBody, diags := plan.requestBody(ctx)
	if diags.HasError() {
		return sourceV2Model{}, diags
	}

	if plan.TestConnection.ValueBool() {
		diags.Append(testSourceV2Connection(ctx, clients, requestBody)...)
		if diags.HasError() {
			return sourceV2Model{}, diags
		}
	}

	source, ds := doRetryingUntilCredentialsUsable[json.RawMessage](ctx, "Unable to create source",
		func() (*http.Response, error) {
			return clients.Client.PublicCreateSourceV2WithBody(ctx, jsonContentType, bytes.NewReader(requestBody))
		})
	diags.Append(ds...)
	if diags.HasError() {
		return sourceV2Model{}, diags
	}

	newState, ds := sourceV2ModelFromResponse(ctx, source, plan)
	diags.Append(ds...)
	return newState, diags
}

// doRetryingUntilCredentialsUsable runs call with apicall.Do, retrying while the API reports that the credentials
// of the source can't be used.
//
// Credentials created shortly before the source (typically by a sifflet_credentials resource in the same
// apply) may not be usable by the API yet: creating the source (or testing the connection to it) can then fail with
// "Failed to validate credentials", even once the credentials can be read back. Retry on this error for a short time
// (as long as sifflet_credentials waits for its credentials to be readable after creating them).
func doRetryingUntilCredentialsUsable[T any](ctx context.Context, summary string, call apicall.Call) (T, diag.Diagnostics) {
	const maxAttempts = 20
	for attempt := 1; ; attempt++ {
		result, status, diags := apicall.Do[T](ctx, summary, call)
		credentialsNotUsableYet := status == http.StatusBadRequest && len(diags) > 0 &&
			strings.Contains(diags[0].Detail(), "Failed to validate credentials")
		if !credentialsNotUsableYet || attempt == maxAttempts {
			return result, diags
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// testSourceV2Connection tests the connection to the source described by requestBody (the body of the request that
// creates or updates the source). It returns an error diagnostic if the test fails, and a warning diagnostic if the
// test returned warnings.
func testSourceV2Connection(ctx context.Context, clients *apiclients.HttpClients, requestBody []byte) diag.Diagnostics {
	result, diags := doRetryingUntilCredentialsUsable[sifflet.PublicTestSourceConnectionResponseV2Dto](ctx,
		"Connection test failed",
		func() (*http.Response, error) {
			return clients.Client.PublicTestSourceConnectionV2WithBody(ctx, jsonContentType, bytes.NewReader(requestBody))
		})
	if diags.HasError() {
		return diags
	}
	diags.Append(connectionTestDiagnostics(result)...)
	return diags
}

// connectionTestDiagnostics converts the result of a connection test into diagnostics.
func connectionTestDiagnostics(result sifflet.PublicTestSourceConnectionResponseV2Dto) diag.Diagnostics {
	var diags diag.Diagnostics
	messages := func(m *[]string) string {
		if m == nil || len(*m) == 0 {
			return ""
		}
		return "\n- " + strings.Join(*m, "\n- ")
	}

	status := sifflet.PublicTestSourceConnectionResponseV2DtoStatus("")
	if result.Status != nil {
		status = *result.Status
	}
	switch status {
	case sifflet.PublicTestSourceConnectionResponseV2DtoStatusSUCCESS:
	case sifflet.PublicTestSourceConnectionResponseV2DtoStatusWARNING:
		diags.AddWarning("Connection test returned warnings",
			"The connection test of the source succeeded with warnings:"+messages(result.WarningMessages))
	default:
		detail := "The connection test of the source failed, so the source wasn't created or updated."
		if errs := messages(result.ErrorMessages); errs != "" {
			detail += "\n\nErrors:" + errs
		} else {
			detail += fmt.Sprintf(" (status %q, without error message)", status)
		}
		if warnings := messages(result.WarningMessages); warnings != "" {
			detail += "\n\nWarnings:" + warnings
		}
		diags.AddError("Connection test failed", detail)
	}
	return diags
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

	if plan.TestConnection.ValueBool() {
		diags.Append(testSourceV2Connection(ctx, clients, requestBody)...)
		if diags.HasError() {
			return sourceV2Model{}, diags
		}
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
