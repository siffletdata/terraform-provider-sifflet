package tag

import (
	"context"
	"net/http"

	sifflet "terraform-provider-sifflet/internal/alphaclient"
	"terraform-provider-sifflet/internal/apicall"
	"terraform-provider-sifflet/internal/apiclients"
	"terraform-provider-sifflet/internal/crud"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

var (
	_ resource.Resource                = &tagResource{}
	_ resource.ResourceWithConfigure   = &tagResource{}
	_ resource.ResourceWithImportState = &tagResource{}
)

func newTagResource() resource.Resource {
	return &tagResource{crud.NewResource(crud.ResourceDefinition[tagModel]{
		TypeName:          "tag",
		Schema:            func(context.Context) schema.Schema { return tagResourceSchema() },
		CreateInSifflet:   createTag,
		ReadFromSifflet:   readTag,
		UpdateInSifflet:   updateTag,
		DeleteFromSifflet: deleteTag,
	})}
}

type tagResource struct {
	crud.Resource[tagModel]
}

func tagResourceSchema() schema.Schema {
	return schema.Schema{
		Version:     1,
		Description: "Manage a Sifflet tag.",
		MarkdownDescription: `Tags are used to classify data in Sifflet.

This resource manages 'regular' tags. See the [Sifflet documentation](https://docs.siffletdata.com/docs/tags) for more about tag types.",
		`,
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:    true,
				Description: "Tag ID.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				Required:    true,
				Description: "Tag name.",
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			"description": schema.StringAttribute{
				Description: "Tag description.",
				Optional:    true,
			},
		},
	}
}

func createTag(ctx context.Context, clients *apiclients.HttpClients, plan tagModel) (tagModel, diag.Diagnostics) {
	tagDto, diags := plan.ToCreateDto(ctx)
	if diags.HasError() {
		return tagModel{}, diags
	}

	tagResponse, _, ds := apicall.Do[sifflet.TagDto](ctx, "Unable to create tag",
		func() (*http.Response, error) { return clients.AlphaClient.CreateTag(ctx, tagDto) })
	diags.Append(ds...)
	if diags.HasError() {
		return tagModel{}, diags
	}

	var newState tagModel
	diags.Append(newState.FromDto(ctx, tagResponse)...)
	return newState, diags
}

func readTag(ctx context.Context, clients *apiclients.HttpClients, state tagModel) (tagModel, bool, diag.Diagnostics) {
	id, diags := state.ModelId()
	if diags.HasError() {
		return tagModel{}, true, diags
	}

	tagResponse, status, ds := apicall.Do[sifflet.TagDto](ctx, "Unable to read tag",
		func() (*http.Response, error) { return clients.AlphaClient.GetTagById(ctx, id) })
	if status == http.StatusNotFound {
		// The tag was deleted outside of Terraform: remove it from the state so that it's planned for re-creation.
		return tagModel{}, false, diags
	}
	diags.Append(ds...)
	if diags.HasError() {
		return tagModel{}, true, diags
	}

	var newState tagModel
	diags.Append(newState.FromDto(ctx, tagResponse)...)
	return newState, true, diags
}

func updateTag(ctx context.Context, clients *apiclients.HttpClients, plan tagModel) (tagModel, diag.Diagnostics) {
	id, diags := plan.ModelId()
	if diags.HasError() {
		return tagModel{}, diags
	}

	tagDto, ds := plan.ToUpdateDto(ctx)
	diags.Append(ds...)
	if diags.HasError() {
		return tagModel{}, diags
	}

	tagResponse, _, ds := apicall.Do[sifflet.TagDto](ctx, "Unable to update tag",
		func() (*http.Response, error) { return clients.AlphaClient.UpdateTag(ctx, id, tagDto) })
	diags.Append(ds...)
	if diags.HasError() {
		return tagModel{}, diags
	}

	var newState tagModel
	diags.Append(newState.FromDto(ctx, tagResponse)...)
	return newState, diags
}

func deleteTag(ctx context.Context, clients *apiclients.HttpClients, state tagModel) diag.Diagnostics {
	id, diags := state.ModelId()
	if diags.HasError() {
		return diags
	}

	_, ds := apicall.DoNoContent(ctx, "Unable to delete tag",
		func() (*http.Response, error) { return clients.AlphaClient.DeleteTag(ctx, id) })
	diags.Append(ds...)
	return diags
}
