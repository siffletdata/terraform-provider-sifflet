package team

import (
	"context"
	"net/http"

	"terraform-provider-sifflet/internal/apicall"
	"terraform-provider-sifflet/internal/apiclients"
	sifflet "terraform-provider-sifflet/internal/client"
	"terraform-provider-sifflet/internal/crud"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

var (
	_ resource.Resource                = &teamResource{}
	_ resource.ResourceWithConfigure   = &teamResource{}
	_ resource.ResourceWithImportState = &teamResource{}
)

func newTeamResource() resource.Resource {
	return &teamResource{crud.NewResource(crud.ResourceDefinition[teamModel]{
		TypeName:          "team",
		Schema:            func(context.Context) schema.Schema { return teamResourceSchema() },
		CreateInSifflet:   createTeam,
		ReadFromSifflet:   readTeam,
		UpdateInSifflet:   updateTeam,
		DeleteFromSifflet: deleteTeam,
	})}
}

type teamResource struct {
	crud.Resource[teamModel]
}

func teamResourceSchema() schema.Schema {
	return schema.Schema{
		Description:         "Manage a Sifflet team.",
		MarkdownDescription: "Manage a Sifflet team. See the [Sifflet documentation about teams](https://docs.siffletdata.com/docs/teams) for more information.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "Team ID.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				Description: "Team name.",
				Required:    true,
			},
			"description": schema.StringAttribute{
				Description: "Team description.",
				Optional:    true,
			},
			"domain_permissions": schema.SetNestedAttribute{
				Description: "Domain permissions granted to the team.",
				Optional:    true,
				Computed:    true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"domain_id": schema.StringAttribute{
							Description: "Domain ID. This can be retrieved from the domain details page from the Sifflet UI or from the sifflet_domain data source or resource.",
							Required:    true,
						},
						"domain_role": schema.StringAttribute{
							Description: "Team role in the domain. One of 'EDITOR', 'VIEWER', 'CATALOG_EDITOR', 'MONITOR_RESPONDER'.",
							Required:    true,
						},
					},
				},
			},
			"users": schema.SetNestedAttribute{
				Description: "Users belonging to the team. Each user must be specified by either user_id or email.",
				Optional:    true,
				Computed:    true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"user_id": schema.StringAttribute{
							Description: "User ID. Either user_id or email must be specified.",
							Optional:    true,
							Computed:    true,
							Validators: []validator.String{
								stringvalidator.ExactlyOneOf(
									path.MatchRelative().AtParent().AtName("email"),
								),
							},
						},
						"email": schema.StringAttribute{
							Description: "User email. Either user_id or email must be specified.",
							Optional:    true,
							Computed:    true,
							Validators: []validator.String{
								stringvalidator.ExactlyOneOf(
									path.MatchRelative().AtParent().AtName("user_id"),
								),
							},
						},
					},
				},
			},
		},
	}
}

func createTeam(ctx context.Context, clients *apiclients.HttpClients, plan teamModel) (teamModel, diag.Diagnostics) {
	teamDto, diags := plan.ToCreateDto(ctx)
	if diags.HasError() {
		return teamModel{}, diags
	}

	teamResponse, _, ds := apicall.Do[sifflet.PublicGetTeamDto](ctx, "Unable to create team",
		func() (*http.Response, error) { return clients.Client.PublicCreateTeam(ctx, teamDto) })
	diags.Append(ds...)
	if diags.HasError() {
		return teamModel{}, diags
	}

	var newState teamModel
	diags.Append(newState.FromDto(ctx, teamResponse)...)
	return newState, diags
}

func readTeam(ctx context.Context, clients *apiclients.HttpClients, state teamModel) (teamModel, bool, diag.Diagnostics) {
	id, diags := state.ModelId()
	if diags.HasError() {
		return teamModel{}, true, diags
	}

	teamResponse, status, ds := apicall.Do[sifflet.PublicGetTeamDto](ctx, "Unable to read team",
		func() (*http.Response, error) { return clients.Client.PublicGetTeam(ctx, id) })
	if status == http.StatusNotFound {
		// The team was deleted outside of Terraform: remove it from the state so that it's planned for re-creation.
		return teamModel{}, false, diags
	}
	diags.Append(ds...)
	if diags.HasError() {
		return teamModel{}, true, diags
	}

	var newState teamModel
	diags.Append(newState.FromDto(ctx, teamResponse)...)
	return newState, true, diags
}

func updateTeam(ctx context.Context, clients *apiclients.HttpClients, plan teamModel) (teamModel, diag.Diagnostics) {
	id, diags := plan.ModelId()
	if diags.HasError() {
		return teamModel{}, diags
	}

	teamDto, ds := plan.ToUpdateDto(ctx)
	diags.Append(ds...)
	if diags.HasError() {
		return teamModel{}, diags
	}

	teamResponse, _, ds := apicall.Do[sifflet.PublicGetTeamDto](ctx, "Unable to update team",
		func() (*http.Response, error) { return clients.Client.PublicUpdateTeam(ctx, id, teamDto) })
	diags.Append(ds...)
	if diags.HasError() {
		return teamModel{}, diags
	}

	var newState teamModel
	diags.Append(newState.FromDto(ctx, teamResponse)...)
	return newState, diags
}

func deleteTeam(ctx context.Context, clients *apiclients.HttpClients, state teamModel) diag.Diagnostics {
	id, diags := state.ModelId()
	if diags.HasError() {
		return diags
	}

	_, ds := apicall.DoNoContent(ctx, "Unable to delete team",
		func() (*http.Response, error) { return clients.Client.PublicDeleteTeam(ctx, id) })
	diags.Append(ds...)
	return diags
}
