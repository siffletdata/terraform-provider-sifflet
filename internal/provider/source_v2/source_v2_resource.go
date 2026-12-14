package source_v2

import (
	"context"
	"net/http"
	"strings"
	"time"

	"terraform-provider-sifflet/internal/apicall"
	"terraform-provider-sifflet/internal/apiclients"
	sifflet "terraform-provider-sifflet/internal/client"
	"terraform-provider-sifflet/internal/crud"
	parameters "terraform-provider-sifflet/internal/provider/source_v2/parameters_v2"

	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework-validators/resourcevalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

var (
	_ resource.Resource                     = &sourceV2Resource{}
	_ resource.ResourceWithConfigure        = &sourceV2Resource{}
	_ resource.ResourceWithImportState      = &sourceV2Resource{}
	_ resource.ResourceWithModifyPlan       = &sourceV2Resource{}
	_ resource.ResourceWithConfigValidators = &sourceV2Resource{}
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

	var parametersModel parameters.ParametersModel
	resp.Diagnostics.Append(plan.Parameters.As(ctx, &parametersModel, basetypes.ObjectAsOptions{})...)
	if resp.Diagnostics.HasError() {
		return
	}

	sourceType, diags := parametersModel.GetSourceParameters(ctx)
	if diags.HasError() {
		// not adding an error diagnostic here (the source type may still be unknown at that point, for instance if dynamic blocks are used).
		return
	}

	diags = resp.Plan.SetAttribute(ctx, path.Root("parameters").AtName("source_type"), sourceType.SchemaSourceType())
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

type sourceV2Resource struct {
	crud.Resource[sourceV2Model]
}

func SourceV2ResourceSchema(ctx context.Context) schema.Schema {
	return schema.Schema{
		Description: "A Sifflet source.",
		MarkdownDescription: `A Sifflet source. A source is any system that's monitored by Sifflet.

The sifflet_source_v2 resource will create a source including all assets associated with that source, and discovery on future assets will be enabled. Configuring which assets are included and if discovery is enabled is only possible through the UI at the moment, and will be added later to the terraform provider.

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
			"parameters": parameters.ParametersModel{}.TerraformSchema(),
		},
	}

}

func createSourceV2(ctx context.Context, clients *apiclients.HttpClients, plan sourceV2Model) (sourceV2Model, diag.Diagnostics) {
	sourceBody, diags := plan.ToCreateDto(ctx)
	if diags.HasError() {
		return sourceV2Model{}, diags
	}

	requestBody := sifflet.PublicCreateSourceV2JSONRequestBody(sourceBody)
	// Credentials created shortly before the source (typically by a sifflet_credentials resource in the same
	// apply) may not be usable by the API yet: creating the source can then fail with "Failed to validate
	// credentials", even once the credentials can be read back. Retry on this error for a short time (as long as
	// sifflet_credentials waits for its credentials to be readable after creating them).
	var sourceDto sifflet.SiffletPublicGetSourceV2Dto
	maxAttempts := 20
	for attempt := 1; ; attempt++ {
		dto, status, ds := apicall.Do[sifflet.SiffletPublicGetSourceV2Dto](ctx, "Unable to create source",
			func() (*http.Response, error) { return clients.Client.PublicCreateSourceV2(ctx, requestBody) })
		credentialsNotUsableYet := status == http.StatusBadRequest && len(ds) > 0 &&
			strings.Contains(ds[0].Detail(), "Failed to validate credentials")
		if !credentialsNotUsableYet || attempt == maxAttempts {
			sourceDto = dto
			diags.Append(ds...)
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	if diags.HasError() {
		return sourceV2Model{}, diags
	}

	var newState sourceV2Model
	diags.Append(newState.FromDto(ctx, sourceDto)...)
	return newState, diags
}

func readSourceV2(ctx context.Context, clients *apiclients.HttpClients, state sourceV2Model) (sourceV2Model, bool, diag.Diagnostics) {
	id, diags := state.ModelId()
	if diags.HasError() {
		return sourceV2Model{}, true, diags
	}

	sourceDto, status, ds := apicall.Do[sifflet.SiffletPublicGetSourceV2Dto](ctx, "Unable to read source",
		func() (*http.Response, error) { return clients.Client.PublicGetSourceV2(ctx, id) })
	if status == http.StatusNotFound {
		// The source was deleted outside of Terraform: remove it from the state so that it's planned for re-creation.
		return sourceV2Model{}, false, diags
	}
	diags.Append(ds...)
	if diags.HasError() {
		return sourceV2Model{}, true, diags
	}

	var newState sourceV2Model
	diags.Append(newState.FromDto(ctx, sourceDto)...)
	return newState, true, diags
}

func updateSourceV2(ctx context.Context, clients *apiclients.HttpClients, plan sourceV2Model) (sourceV2Model, diag.Diagnostics) {
	id, diags := plan.ModelId()
	if diags.HasError() {
		return sourceV2Model{}, diags
	}

	body, ds := plan.ToUpdateDto(ctx)
	diags.Append(ds...)
	if diags.HasError() {
		return sourceV2Model{}, diags
	}

	sourceDto, _, ds := apicall.Do[sifflet.SiffletPublicGetSourceV2Dto](ctx, "Unable to update source",
		func() (*http.Response, error) {
			return clients.Client.PublicEditSourceV2(ctx, id, sifflet.PublicEditSourceV2JSONRequestBody(body))
		})
	diags.Append(ds...)
	if diags.HasError() {
		return sourceV2Model{}, diags
	}

	var newState sourceV2Model
	diags.Append(newState.FromDto(ctx, sourceDto)...)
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

// ConfigValidators ensures exactly one source type is configured in parameters
// This prevents users from accidentally configuring multiple source types
// which would result in ambiguous behavior.
func (r sourceV2Resource) ConfigValidators(ctx context.Context) []resource.ConfigValidator {
	types := parameters.GetAllSourceTypes()
	paths := make([]path.Expression, len(types))
	for i, sourceType := range types {
		paths[i] = path.MatchRoot("parameters").AtName(sourceType)
	}

	return []resource.ConfigValidator{
		resourcevalidator.ExactlyOneOf(
			paths...,
		),
	}
}
