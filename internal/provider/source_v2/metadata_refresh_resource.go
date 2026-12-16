package source_v2

import (
	"context"
	"fmt"
	"time"

	"terraform-provider-sifflet/internal/apiclients"
	"terraform-provider-sifflet/internal/crud"
	"terraform-provider-sifflet/internal/tfutils"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/mapplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                = &metadataRefreshResource{}
	_ resource.ResourceWithConfigure   = &metadataRefreshResource{}
	_ resource.ResourceWithModifyPlan  = &metadataRefreshResource{}
	_ resource.ResourceWithImportState = &metadataRefreshResource{}
)

// defaultMetadataRefreshCreateTimeout is the default time to wait for a metadata refresh to finish.
const defaultMetadataRefreshCreateTimeout = 1 * time.Hour

type metadataRefreshModel struct {
	ID                types.String   `tfsdk:"id"`
	SourceID          types.String   `tfsdk:"source_id"`
	Triggers          types.Map      `tfsdk:"triggers"`
	WaitForCompletion types.Bool     `tfsdk:"wait_for_completion"`
	MaxAge            types.String   `tfsdk:"max_age"`
	LastRunStatus     types.String   `tfsdk:"last_run_status"`
	LastRunStartedAt  types.String   `tfsdk:"last_run_started_at"`
	Timeouts          timeouts.Value `tfsdk:"timeouts"`
}

var _ crud.WithTimeouts = &metadataRefreshModel{}

func (m metadataRefreshModel) GetTimeouts() timeouts.Value {
	return m.Timeouts
}

func (m *metadataRefreshModel) SetTimeouts(t timeouts.Value) {
	m.Timeouts = t
}

func (m metadataRefreshModel) sourceUUID() (uuid.UUID, diag.Diagnostics) {
	id, err := uuid.Parse(m.SourceID.ValueString())
	if err != nil {
		return uuid.Nil, tfutils.ErrToDiags("Could not parse source_id as UUID", err)
	}
	return id, nil
}

// maxAge returns the parsed max_age attribute, or 0 when it's not set.
func (m metadataRefreshModel) maxAge() (time.Duration, diag.Diagnostics) {
	if m.MaxAge.IsNull() || m.MaxAge.IsUnknown() {
		return 0, nil
	}
	d, err := time.ParseDuration(m.MaxAge.ValueString())
	if err != nil {
		return 0, tfutils.ErrToDiags("Could not parse max_age", err)
	}
	return d, nil
}

// withLastRun returns a copy of the model holding run as its last run attributes.
func (m metadataRefreshModel) withLastRun(run *lastRun) metadataRefreshModel {
	if run == nil {
		m.LastRunStatus = types.StringNull()
		m.LastRunStartedAt = types.StringNull()
	} else {
		m.LastRunStatus = types.StringValue(run.Status)
		m.LastRunStartedAt = types.StringValue(run.StartedAt.UTC().Format(time.RFC3339))
	}
	return m
}

// lastRun returns the last run recorded in the model (nil if none).
func (m metadataRefreshModel) lastRun() (*lastRun, diag.Diagnostics) {
	if m.LastRunStatus.IsNull() || m.LastRunStatus.IsUnknown() {
		return nil, nil
	}
	startedAt, err := time.Parse(time.RFC3339, m.LastRunStartedAt.ValueString())
	if err != nil {
		return nil, tfutils.ErrToDiags("Could not parse last_run_started_at", err)
	}
	return &lastRun{Status: m.LastRunStatus.ValueString(), StartedAt: startedAt}, nil
}

type metadataRefreshResource struct {
	crud.Resource[metadataRefreshModel]
}

func newMetadataRefreshResource() resource.Resource {
	return &metadataRefreshResource{crud.NewResource(crud.ResourceDefinition[metadataRefreshModel]{
		TypeName:             "source_v2_metadata_refresh",
		Schema:               metadataRefreshResourceSchema,
		CreateInSifflet:      createMetadataRefresh,
		ReadFromSifflet:      readMetadataRefresh,
		UpdateInSifflet:      updateMetadataRefresh,
		DeleteFromSifflet:    deleteMetadataRefresh,
		DefaultCreateTimeout: defaultMetadataRefreshCreateTimeout,
	})}
}

func metadataRefreshResourceSchema(ctx context.Context) schema.Schema {
	return schema.Schema{
		Description: "Ensures that a Sifflet source (sifflet_source_v2) has a recent metadata refresh, triggering one when needed.",
		MarkdownDescription: `Ensures that a Sifflet source (` + "`sifflet_source_v2`" + `) has a recent metadata refresh, triggering one when needed.

A metadata refresh (also called a source run) collects the metadata of the source: assets, schemas, lineage, and so on.

This resource doesn't create any object in Sifflet. It represents the fact that the source has a recent successful metadata refresh:

* when created (or replaced), it triggers a metadata refresh of the source, and by default waits for it to finish.
  If a metadata refresh is already in progress, it waits for that one instead of triggering a new one. If ` + "`max_age`" + ` is set and
  the last metadata refresh succeeded within ` + "`max_age`" + `, it does nothing.
* when ` + "`max_age`" + ` is set, the resource is planned for replacement (which triggers a new metadata refresh) when the last metadata refresh
  of the source failed, or started more than ` + "`max_age`" + ` ago. Metadata refreshes count no matter how they were started: schedule,
  Sifflet UI, or changes to the source.
* changing ` + "`source_id`" + ` or ` + "`triggers`" + ` replaces the resource, which triggers a new metadata refresh.
* destroying the resource does nothing in Sifflet.

When waiting for completion, a failed metadata refresh is reported as an error, and the resource is not saved in the state: the next apply triggers a
new metadata refresh. The Sifflet API doesn't expose the cause of the failure: check the **Source Details** of the source, in **Integrations > Sources**
in the Sifflet UI.

~> If Sifflet can't load the list of assets of a source that was never refreshed successfully (for example, because the credentials are invalid), the
metadata refresh never starts, and the resource waits until it times out. See the documentation of ` + "`sifflet_source_v2`" + ` for details.

~> Creating or updating a ` + "`sifflet_source_v2`" + ` already starts a metadata refresh of the source. A ` + "`sifflet_source_v2_metadata_refresh`" + ` resource
for a source created in the same apply typically waits for that refresh.

-> This resource works with Terraform and OpenTofu. It doesn't rely on Terraform actions.`,
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "A random identifier of this resource instance. It doesn't correspond to any object in Sifflet.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"source_id": schema.StringAttribute{
				Description: "The ID of the source to refresh (the id attribute of a sifflet_source_v2 resource). Changing it triggers a new metadata refresh.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"triggers": schema.MapAttribute{
				Description: "Arbitrary values that trigger a new metadata refresh when they change, for instance a hash of the value of the credentials used by the source.",
				ElementType: types.StringType,
				Optional:    true,
				PlanModifiers: []planmodifier.Map{
					mapplanmodifier.RequiresReplace(),
				},
			},
			"wait_for_completion": schema.BoolAttribute{
				Description: "Whether to wait for the metadata refresh to finish, and fail if it fails. Defaults to true. " +
					"When false, the resource is created as soon as the metadata refresh is triggered.",
				Optional: true,
				Computed: true,
				Default:  booldefault.StaticBool(true),
			},
			"max_age": schema.StringAttribute{
				MarkdownDescription: "When set, the last metadata refresh of the source must have succeeded and started within this duration " +
					"(for instance `\"24h\"` or `\"30m\"`): otherwise, the resource is planned for replacement, which triggers a new metadata refresh. " +
					"A successful metadata refresh started within this duration also satisfies the resource on creation, without triggering a new one. " +
					"Valid time units are `s`, `m` and `h` (see Go's [time.ParseDuration](https://pkg.go.dev/time#ParseDuration)).",
				Optional: true,
				Validators: []validator.String{
					durationValidator{},
				},
			},
			"last_run_status": schema.StringAttribute{
				Description: "Status of the last metadata refresh of the source, as of the last apply or refresh: RUNNING, SUCCESS or FAILURE. " +
					"Null if the source has never been refreshed.",
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"last_run_started_at": schema.StringAttribute{
				Description: "When the last metadata refresh of the source started (RFC 3339 timestamp), as of the last apply or refresh. " +
					"Null if the source has never been refreshed.",
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"timeouts": timeouts.Attributes(ctx, timeouts.Opts{
				Create:            true,
				Read:              true,
				CreateDescription: "How long to wait for the metadata refresh to finish. Defaults to 1h.",
			}),
		},
	}
}

// ModifyPlan plans a replacement (and thus a new metadata refresh) when max_age is set and the last metadata
// refresh, as read during the refresh of the state, is stale.
func (r *metadataRefreshResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() {
		// Creation or destruction.
		return
	}

	var plan, state metadataRefreshModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	maxAge, diags := plan.maxAge()
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() || maxAge == 0 {
		return
	}
	run, diags := state.lastRun()
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	reason := staleReason(run, maxAge, time.Now())
	if reason == "" {
		return
	}

	// Terraform only replaces the resource if an attribute marked as requiring replacement changes: mark the last
	// run attributes as unknown (they will change once the new metadata refresh is triggered).
	resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("last_run_status"), types.StringUnknown())...)
	resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("last_run_started_at"), types.StringUnknown())...)
	resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("id"), types.StringUnknown())...)
	resp.RequiresReplace = append(resp.RequiresReplace, path.Root("last_run_status"))
	resp.Diagnostics.AddWarning(
		"Metadata refresh planned",
		fmt.Sprintf("A new metadata refresh of source %s is planned: %s.", state.SourceID.ValueString(), reason),
	)
}

// ImportState is not supported: the resource doesn't correspond to any object in Sifflet.
func (r *metadataRefreshResource) ImportState(_ context.Context, _ resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resp.Diagnostics.AddError(
		"Import not supported",
		"sifflet_source_v2_metadata_refresh doesn't correspond to an object in Sifflet and can't be imported: add it to the configuration instead.",
	)
}

func createMetadataRefresh(ctx context.Context, clients *apiclients.HttpClients, plan metadataRefreshModel) (metadataRefreshModel, diag.Diagnostics) {
	sourceID, diags := plan.sourceUUID()
	if diags.HasError() {
		return metadataRefreshModel{}, diags
	}
	maxAge, ds := plan.maxAge()
	diags.Append(ds...)
	if diags.HasError() {
		return metadataRefreshModel{}, diags
	}

	run, ds := ensureRecentRefresh(ctx, httpRefreshAPI{clients: clients, sourceID: sourceID}, ensureRefreshOptions{
		sourceID: sourceID.String(),
		maxAge:   maxAge,
		wait:     plan.WaitForCompletion.ValueBool(),
		now:      time.Now,
	})
	diags.Append(ds...)
	if diags.HasError() {
		return metadataRefreshModel{}, diags
	}

	newState := plan.withLastRun(run)
	newState.ID = types.StringValue(uuid.New().String())
	return newState, diags
}

func readMetadataRefresh(ctx context.Context, clients *apiclients.HttpClients, state metadataRefreshModel) (metadataRefreshModel, bool, diag.Diagnostics) {
	sourceID, diags := state.sourceUUID()
	if diags.HasError() {
		return metadataRefreshModel{}, true, diags
	}
	run, found, ds := httpRefreshAPI{clients: clients, sourceID: sourceID}.getLastRun(ctx)
	diags.Append(ds...)
	if diags.HasError() {
		return metadataRefreshModel{}, true, diags
	}
	if !found {
		// The source was deleted: remove the resource from the state, so that it's planned for re-creation.
		return metadataRefreshModel{}, false, diags
	}
	return state.withLastRun(run), true, diags
}

// updateMetadataRefresh only handles changes to attributes that don't require a new metadata refresh
// (wait_for_completion, max_age, timeouts): nothing to do in Sifflet, apart from reading the last run again.
func updateMetadataRefresh(ctx context.Context, clients *apiclients.HttpClients, plan metadataRefreshModel) (metadataRefreshModel, diag.Diagnostics) {
	newState, _, diags := readMetadataRefresh(ctx, clients, plan)
	if diags.HasError() {
		return metadataRefreshModel{}, diags
	}
	return newState, diags
}

func deleteMetadataRefresh(context.Context, *apiclients.HttpClients, metadataRefreshModel) diag.Diagnostics {
	// Nothing to delete in Sifflet.
	return nil
}

// durationValidator checks that a string attribute is a duration accepted by time.ParseDuration.
type durationValidator struct{}

func (durationValidator) Description(context.Context) string {
	return "value must be a duration such as \"24h\" or \"30m\""
}

func (v durationValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (durationValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	d, err := time.ParseDuration(req.ConfigValue.ValueString())
	if err != nil {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid duration",
			fmt.Sprintf("%q is not a valid duration (for instance \"24h\" or \"30m\"): %s", req.ConfigValue.ValueString(), err))
		return
	}
	if d <= 0 {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid duration", "The duration must be positive.")
	}
}
