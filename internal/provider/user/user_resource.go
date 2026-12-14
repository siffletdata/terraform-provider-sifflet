package user

import (
	"context"
	"net/http"

	"terraform-provider-sifflet/internal/apicall"
	"terraform-provider-sifflet/internal/apiclients"
	sifflet "terraform-provider-sifflet/internal/client"
	"terraform-provider-sifflet/internal/crud"

	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

var (
	_ resource.Resource                     = &userResource{}
	_ resource.ResourceWithConfigure        = &userResource{}
	_ resource.ResourceWithImportState      = &userResource{}
	_ resource.ResourceWithUpgradeState     = &userResource{}
	_ resource.ResourceWithConfigValidators = &userResource{}
	_ resource.ResourceWithModifyPlan       = &userResource{}
)

func newUserResource() resource.Resource {
	return &userResource{crud.NewResource(crud.ResourceDefinition[userModel]{
		TypeName:          "user",
		Schema:            func(context.Context) schema.Schema { return userResourceSchema() },
		CreateInSifflet:   createUser,
		ReadFromSifflet:   readUser,
		UpdateInSifflet:   updateUser,
		DeleteFromSifflet: deleteUser,
	})}
}

type userResource struct {
	crud.Resource[userModel]
}

func userResourceSchema() schema.Schema {
	return schema.Schema{
		Version:             1,
		Description:         "Manage a Sifflet user.",
		MarkdownDescription: "Manage a Sifflet user. See the [Sifflet documentation about access control](https://docs.siffletdata.com/docs/access-control) for more information.\n\nWarning: creating a user will send an email to the specified email address giving them instructions on how to connect to the Sifflet environment.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "User ID.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
					stringplanmodifier.RequiresReplace(),
				},
			},
			"email": schema.StringAttribute{
				Description: "User email. Also used as a the login identifier. Updates require recreating the user.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
				Required: true,
			},
			"name": schema.StringAttribute{
				Description: "User full name.",
				Required:    true,
			},
			"role": schema.StringAttribute{
				Description: "User system role. Determines a user's access and permissions over Sifflet-level settings. One of 'ADMIN', 'EDITOR', 'VIEWER'.",
				Required:    true,
			},
			"permissions": schema.SetNestedAttribute{
				Description: "Per-domain user permissions. Required for non-ADMIN users (must have at least one entry). Must not be set for ADMIN users: ADMINs are automatically granted editor access on all domains.",
				Optional:    true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"domain_id": schema.StringAttribute{
							Description: "Domain ID. This can be retrieved from the domain details page from the Sifflet UI or from the sifflet_domain data source or resource.",
							Required:    true,
						},
						"domain_role": schema.StringAttribute{
							Description: "User role in the domain. One of 'EDITOR', 'VIEWER', 'CATALOG_EDITOR', 'MONITOR_RESPONDER'.",
							Required:    true,
						},
					},
				},
			},
			"auth_types": schema.SetAttribute{
				ElementType: types.StringType,
				Description: "Authorized authentication types for the user. Possible values are 'SAML2' and 'LOGIN_PASSWORD'. Default is ['SAML2'] if your Sifflet instance has SSO enabled, and ['LOGIN_PASSWORD', 'SAML2'] otherwise.",
				Optional:    true,
				Computed:    true,
				Validators: []validator.Set{
					setvalidator.SizeAtLeast(1),
				},
				PlanModifiers: []planmodifier.Set{
					setplanmodifier.UseStateForUnknown(),
				},
			},
		},
	}
}

// permissionsAdminValidator enforces that:
//   - ADMIN users must not have permissions set (the API auto-assigns editor access on all domains)
//   - non-ADMIN users must have at least one permission entry
type permissionsAdminValidator struct{}

func (v permissionsAdminValidator) Description(_ context.Context) string {
	return "Validates that permissions is not set for ADMIN users and has at least one entry for non-ADMIN users."
}

func (v permissionsAdminValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v permissionsAdminValidator) ValidateResource(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config userModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Skip the validation below when values are not yet known at the validation stage.
	if config.Role.IsUnknown() || config.Permissions.IsUnknown() {
		return
	}

	isAdmin := config.Role.ValueString() == "ADMIN"
	permissionsSet := !config.Permissions.IsNull() && len(config.Permissions.Elements()) > 0

	if isAdmin && permissionsSet {
		resp.Diagnostics.AddAttributeError(
			path.Root("permissions"),
			"permissions must not be set for ADMIN users",
			"ADMIN users are automatically granted editor access on all domains. Do not provide the permissions attribute.",
		)
	} else if !isAdmin && !permissionsSet {
		resp.Diagnostics.AddAttributeError(
			path.Root("permissions"),
			"permissions must be set for non-ADMIN users",
			"Non-ADMIN users must have at least one domain permission entry.",
		)
	}
}

func (r userResource) ConfigValidators(_ context.Context) []resource.ConfigValidator {
	return []resource.ConfigValidator{
		permissionsAdminValidator{},
	}
}

// ModifyPlan ensures that permissions is null in the plan for ADMIN users, preventing
// "Provider produced inconsistent result after apply" errors when transitioning to/from ADMIN.
func (r *userResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	// Nothing to do when destroying
	if req.Plan.Raw.IsNull() {
		return
	}

	var plan userModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if plan.Role.ValueString() == "ADMIN" {
		plan.Permissions = types.SetNull(types.ObjectType{AttrTypes: permissionModel{}.AttributeTypes()})
		resp.Diagnostics.Append(resp.Plan.Set(ctx, plan)...)
	}
}

func createUser(ctx context.Context, clients *apiclients.HttpClients, plan userModel) (userModel, diag.Diagnostics) {
	userDto, diags := plan.ToCreateDto(ctx)
	if diags.HasError() {
		return userModel{}, diags
	}

	userResponse, _, ds := apicall.Do[sifflet.PublicUserGetDto](ctx, "Unable to create user",
		func() (*http.Response, error) { return clients.Client.PublicCreateUser(ctx, userDto) })
	diags.Append(ds...)
	if diags.HasError() {
		return userModel{}, diags
	}

	var newState userModel
	diags.Append(newState.FromDto(ctx, userResponse)...)
	return newState, diags
}

func readUser(ctx context.Context, clients *apiclients.HttpClients, state userModel) (userModel, bool, diag.Diagnostics) {
	id, diags := state.ModelId()
	if diags.HasError() {
		return userModel{}, true, diags
	}

	userResponse, status, ds := apicall.Do[sifflet.PublicUserGetDto](ctx, "Unable to read user",
		func() (*http.Response, error) { return clients.Client.PublicGetUser(ctx, id) })
	if status == http.StatusNotFound {
		// The user was deleted outside of Terraform: remove it from the state so that it's planned for re-creation.
		return userModel{}, false, diags
	}
	diags.Append(ds...)
	if diags.HasError() {
		return userModel{}, true, diags
	}

	var newState userModel
	diags.Append(newState.FromDto(ctx, userResponse)...)
	return newState, true, diags
}

func updateUser(ctx context.Context, clients *apiclients.HttpClients, plan userModel) (userModel, diag.Diagnostics) {
	id, diags := plan.ModelId()
	if diags.HasError() {
		return userModel{}, diags
	}

	updateDto, ds := plan.ToUpdateDto(ctx)
	diags.Append(ds...)
	if diags.HasError() {
		return userModel{}, diags
	}

	updateResponse, _, ds := apicall.Do[sifflet.PublicUserGetDto](ctx, "Unable to update user",
		func() (*http.Response, error) { return clients.Client.PublicUpdateUser(ctx, id, updateDto) })
	diags.Append(ds...)
	if diags.HasError() {
		return userModel{}, diags
	}

	var newState userModel
	diags.Append(newState.FromDto(ctx, updateResponse)...)
	return newState, diags
}

func deleteUser(ctx context.Context, clients *apiclients.HttpClients, state userModel) diag.Diagnostics {
	id, diags := state.ModelId()
	if diags.HasError() {
		return diags
	}

	_, ds := apicall.DoNoContent(ctx, "Unable to delete user",
		func() (*http.Response, error) { return clients.Client.PublicDeleteUser(ctx, id) })
	diags.Append(ds...)
	return diags
}

func (r *userResource) UpgradeState(ctx context.Context) map[int64]resource.StateUpgrader {
	// Build v0 schema by copying v1 and overriding only the changed attribute
	v0Schema := userResourceSchema()
	v0Schema.Version = 0

	// Override permissions to be ListNestedAttribute (v0) instead of SetNestedAttribute (v1)
	v0Schema.Attributes["permissions"] = schema.ListNestedAttribute{
		Description: "Per-domain user permissions. Can not be empty.",
		Required:    true,
		NestedObject: schema.NestedAttributeObject{
			Attributes: map[string]schema.Attribute{
				"domain_id": schema.StringAttribute{
					Description: "Domain ID.",
					Required:    true,
				},
				"domain_role": schema.StringAttribute{
					Description: "User role in the domain.",
					Required:    true,
				},
			},
		},
	}

	return map[int64]resource.StateUpgrader{
		0: {
			PriorSchema: &v0Schema,
			StateUpgrader: func(ctx context.Context, req resource.UpgradeStateRequest, resp *resource.UpgradeStateResponse) {
				type userModelV0 struct {
					Id          types.String `tfsdk:"id"`
					Name        types.String `tfsdk:"name"`
					Email       types.String `tfsdk:"email"`
					Role        types.String `tfsdk:"role"`
					Permissions types.List   `tfsdk:"permissions"`
					AuthTypes   types.Set    `tfsdk:"auth_types"`
				}

				var priorState userModelV0
				resp.Diagnostics.Append(req.State.Get(ctx, &priorState)...)
				if resp.Diagnostics.HasError() {
					return
				}

				// Convert permissions from List to Set
				permissionAttrTypes := permissionModel{}.AttributeTypes()
				var permissionsUpgraded types.Set
				if !priorState.Permissions.IsNull() && !priorState.Permissions.IsUnknown() {
					var permissionObjs []types.Object
					resp.Diagnostics.Append(priorState.Permissions.ElementsAs(ctx, &permissionObjs, false)...)
					if resp.Diagnostics.HasError() {
						return
					}
					var ds basetypes.SetValue
					ds, resp.Diagnostics = types.SetValueFrom(ctx, types.ObjectType{AttrTypes: permissionAttrTypes}, permissionObjs)
					if resp.Diagnostics.HasError() {
						return
					}
					permissionsUpgraded = ds
				} else {
					permissionsUpgraded = types.SetNull(types.ObjectType{AttrTypes: permissionAttrTypes})
				}

				upgradedState := userModel{
					Id:          priorState.Id,
					Name:        priorState.Name,
					Email:       priorState.Email,
					Role:        priorState.Role,
					Permissions: permissionsUpgraded,
					AuthTypes:   priorState.AuthTypes,
				}

				resp.Diagnostics.Append(resp.State.Set(ctx, upgradedState)...)
			},
		},
	}
}
