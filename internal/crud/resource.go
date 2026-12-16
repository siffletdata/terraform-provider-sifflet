// Package crud provides generic implementations of the Terraform plugin framework interfaces
// resource.Resource and datasource.DataSource, so that each resource and data source of the provider only
// writes what is specific to it.
// With these abstractions, the resource implementations manipulate our models rather than the framework's
// requests, responses, plan and state.
//
// We do not attempt to abstract away all repeated logic between resources: we try to find a compromise between
// good abstractions that reuse code, and straightforward readability.
//
// # Resources
//
// A resource is made of two parts:
//
//   - the resource struct: the Go type that the provider registers for the resource. It embeds a [Resource]
//     (see below) which implements the methods required by the framework (Create, Update and so on). Any
//     additional optional methods can be directly defined on this resource struct.
//
//   - a [ResourceDefinition], which tells [Resource] what is specific to the resource: its name, its schema,
//     and four functions (CreateInSifflet, ReadFromSifflet, UpdateInSifflet and DeleteFromSifflet) that
//     convert between the resource model and the DTO, and perform API calls. Writing these functions is the
//     main work when adding a resource: see [ResourceDefinition] for what each of them must do.
//
// From the definition, [NewResource] builds a [Resource] to embed in the resource struct. [Resource]
// implements the framework methods Metadata, Schema, Configure, Create, Read, Update, Delete and ImportState
// in a consistent way across resources, calling the functions of the definition.
//
// Example:
//
//	type userResource struct {
//		crud.Resource[userModel]
//	}
//
//	func newUserResource() resource.Resource {
//		return &userResource{crud.NewResource(crud.ResourceDefinition[userModel]{
//			TypeName:          "user",
//			Schema:            func(context.Context) schema.Schema { return userResourceSchema() },
//			CreateInSifflet:   createUser,
//			ReadFromSifflet:   readUser,
//			UpdateInSifflet:   updateUser,
//			DeleteFromSifflet: deleteUser,
//		})}
//	}
//
// Optional framework interfaces (ModifyPlan, ConfigValidators, UpgradeState...) are implemented on the
// resource struct as usual. A resource that needs specific behaviour for one of the framework methods
// implemented by [Resource] can implement that method on the resource struct, which takes precedence over the
// embedded one (see sifflet_credentials for an example). The corresponding function of the definition can then be nil.
//
// # What Resource does around the definition functions
//
// In each of the framework methods Create, Read, Update and Delete, [Resource]:
//
//  1. loads the plan (Create, Update) or the prior state (Read, Delete) into the model M, and stops if this
//     fails;
//  2. derives a context with a timeout: the one set in the model's timeouts attribute if M implements
//     [WithTimeouts], otherwise the default one from [tfutils.DefaultTimeouts];
//  3. calls the matching function of the definition (CreateInSifflet, ReadFromSifflet...);
//  4. adds the diagnostics returned by that function to the response. If any is an error, it stops there and
//     leaves the Terraform state unchanged;
//  5. if ReadFromSifflet reported that the object no longer exists, removes the resource from the state;
//  6. otherwise stores the returned model as the new state.
//
// # Data sources
//
// Data sources work the same way: a data source struct embeds a [DataSource], built with [NewDataSource]
// from a [DataSourceDefinition].
package crud

import (
	"context"
	"fmt"
	"time"

	"terraform-provider-sifflet/internal/apiclients"
	"terraform-provider-sifflet/internal/tfutils"

	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
)

var (
	_ resource.Resource                = &Resource[struct{}]{}
	_ resource.ResourceWithConfigure   = &Resource[struct{}]{}
	_ resource.ResourceWithImportState = &Resource[struct{}]{}
)

// ResourceDefinition holds what is specific to a resource: its name, its schema, and the functions that
// convert between models and API calls. M is the resource model
// (see the model package and CODING.md).
//
// # Contract of the Sifflet functions
//
// CreateInSifflet, ReadFromSifflet, UpdateInSifflet and DeleteFromSifflet act on the object in Sifflet that
// the resource manages.
//
// They receive as arguments:
//
//   - a context with a timeout: pass it to every API call.
//   - the API clients (clients.Client, or clients.AlphaClient for unstable APIs).
//   - the model loaded from the plan or the prior state. In a plan, computed attributes without a
//     plan modifier are unknown (e.g. the ID on creation).
//
// They must:
//
//   - convert the model into the request body (usually with the model's ToCreateDto or ToUpdateDto)
//   - call the API with [terraform-provider-sifflet/internal/apicall.Do] or DoNoContent
//   - convert the response into a new model (usually with the model's FromDto).
//
// Error handling and return values:
//
//   - report every failure (invalid model, API error, conversion error) as an error diagnostic, and return
//     immediately. When the diagnostics hold an error, the returned model is ignored and the Terraform state
//     is left unchanged. Warning diagnostics are shown to the user. apicall already turns unexpected HTTP
//     status codes into error diagnostics with the API error details, so its diagnostics can be returned as
//     they are.
//   - return, on success, the complete new state of the resource, as a model. Every
//     attribute set in the configuration must be equal to its planned value (otherwise Terraform fails with
//     "Provider produced inconsistent result after apply"). The timeouts attribute, if any, can be left
//     empty: it is copied from the plan or prior state.
//
// They must not read or write the Terraform plan, state or response: this is handled by [Resource].
type ResourceDefinition[M any] struct {
	// TypeName is the resource type name without the provider name, e.g. "user" for sifflet_user.
	TypeName string

	// Schema returns the resource schema.
	Schema func(ctx context.Context) schema.Schema

	// CreateInSifflet creates the object described by the plan in Sifflet, and returns the new state.
	//
	// If it fails after the object was created in Sifflet, the object isn't recorded in the Terraform state:
	// keep the work done after the creation call to a minimum.
	//
	// Can be nil only if the resource struct implements the framework method Create itself.
	CreateInSifflet func(ctx context.Context, clients *apiclients.HttpClients, plan M) (M, diag.Diagnostics)

	// ReadFromSifflet fetches the current state of the object described by the prior state.
	//
	// When the object no longer exists in Sifflet (usually when the API returns a 404), it returns
	// found == false and no error: the resource is then removed from the state, and Terraform plans its
	// re-creation. Any other failure is an error, which keeps the prior state and fails the refresh.
	//
	// After `terraform import`, the prior state only holds the import ID attribute (see ImportIDAttribute).
	//
	// Can be nil only if the resource struct implements the framework method Read itself.
	ReadFromSifflet func(ctx context.Context, clients *apiclients.HttpClients, state M) (newState M, found bool, diags diag.Diagnostics)

	// UpdateInSifflet updates the object in Sifflet to match the plan, and returns the new state.
	// The plan holds the object ID when its schema keeps it with UseStateForUnknown.
	//
	// It only receives the plan, as no resource needs the prior state so far. If one does, add the prior
	// state as a parameter (loaded from req.State in Resource.Update) to this interface, rather than
	// overriding the Update implementation of Resource.
	//
	// Can be nil only if the resource struct implements the framework method Update itself.
	UpdateInSifflet func(ctx context.Context, clients *apiclients.HttpClients, plan M) (M, diag.Diagnostics)

	// DeleteFromSifflet deletes the object described by the state from Sifflet. On success, the
	// framework removes the resource from the state. Whether an object that's already gone is a success
	// is up to the resource.
	//
	// Can be nil only if the resource struct implements the framework method Delete itself.
	DeleteFromSifflet func(ctx context.Context, clients *apiclients.HttpClients, state M) diag.Diagnostics

	// ImportIDAttribute is the attribute that receives the ID given to `terraform import`.
	// Defaults to "id".
	ImportIDAttribute string

	// DefaultTimeouts overrides the default timeouts (tfutils.DefaultTimeouts) of the resource, for resources whose
	// operations are expected to take longer than usual. These are used when the configuration doesn't set the
	// timeouts. Zero values keep the default.
	DefaultTimeouts Timeouts
}

// Timeouts holds a timeout per operation. A zero duration means the default timeout of the operation
// (see tfutils.DefaultTimeouts).
type Timeouts struct {
	Create time.Duration
	Read   time.Duration
	Update time.Duration
	Delete time.Duration
}

// orDefault returns timeout, or defaultTimeout if timeout is zero.
func orDefault(timeout time.Duration, defaultTimeout time.Duration) time.Duration {
	if timeout == 0 {
		return defaultTimeout
	}
	return timeout
}

// WithTimeouts is implemented by models with a `timeouts` attribute
// (see github.com/hashicorp/terraform-plugin-framework-timeouts).
// [Resource] then uses these timeouts instead of the defaults.
//
// Warning: [Resource] checks *M against this interface.
// This means that SetTimeouts must have a pointer receiver, otherwise
// the timeouts are silently not copied to the state.
type WithTimeouts interface {
	GetTimeouts() timeouts.Value
	SetTimeouts(timeouts.Value)
}

// Resource implements the framework interface resource.Resource from a [ResourceDefinition], as described
// in the package documentation. Build it with [NewResource], and embed it in the resource struct.
type Resource[M any] struct {
	definition ResourceDefinition[M]
	clients    *apiclients.HttpClients
}

// NewResource returns a [Resource] for the given definition.
func NewResource[M any](definition ResourceDefinition[M]) Resource[M] {
	return Resource[M]{definition: definition}
}

// Clients returns the API clients, once Configure has run. Use it only in framework methods implemented
// by the resource struct.
func (r *Resource[M]) Clients() *apiclients.HttpClients {
	return r.clients
}

func (r *Resource[M]) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_" + r.definition.TypeName
}

func (r *Resource[M]) Schema(ctx context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = r.definition.Schema(ctx)
}

func (r *Resource[M]) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}

	clients, ok := req.ProviderData.(*apiclients.HttpClients)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Resource Configure Type",
			fmt.Sprintf("Expected *HttpClients, got: %T. Please report this issue to the provider developers.", req.ProviderData),
		)

		return
	}

	r.clients = clients
}

func (r *Resource[M]) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	if r.definition.CreateInSifflet == nil {
		resp.Diagnostics.Append(notImplemented("Create"))
		return
	}

	var plan M
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	ctx, cancel, diags := withTimeout(ctx, &plan, timeouts.Value.Create, orDefault(r.definition.DefaultTimeouts.Create, tfutils.DefaultTimeouts.Create))
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	defer cancel()

	newState, diags := r.definition.CreateInSifflet(ctx, r.clients, plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	copyTimeouts(&newState, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, newState)...)
}

func (r *Resource[M]) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	if r.definition.ReadFromSifflet == nil {
		resp.Diagnostics.Append(notImplemented("Read"))
		return
	}

	var state M
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	ctx, cancel, diags := withTimeout(ctx, &state, timeouts.Value.Read, orDefault(r.definition.DefaultTimeouts.Read, tfutils.DefaultTimeouts.Read))
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	defer cancel()

	newState, found, diags := r.definition.ReadFromSifflet(ctx, r.clients, state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	if !found {
		resp.State.RemoveResource(ctx)
		return
	}

	copyTimeouts(&newState, &state)
	resp.Diagnostics.Append(resp.State.Set(ctx, newState)...)
}

func (r *Resource[M]) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	if r.definition.UpdateInSifflet == nil {
		resp.Diagnostics.Append(notImplemented("Update"))
		return
	}

	var plan M
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	ctx, cancel, diags := withTimeout(ctx, &plan, timeouts.Value.Update, orDefault(r.definition.DefaultTimeouts.Update, tfutils.DefaultTimeouts.Update))
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	defer cancel()

	newState, diags := r.definition.UpdateInSifflet(ctx, r.clients, plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	copyTimeouts(&newState, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, newState)...)
}

func (r *Resource[M]) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	if r.definition.DeleteFromSifflet == nil {
		resp.Diagnostics.Append(notImplemented("Delete"))
		return
	}

	var state M
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	ctx, cancel, diags := withTimeout(ctx, &state, timeouts.Value.Delete, orDefault(r.definition.DefaultTimeouts.Delete, tfutils.DefaultTimeouts.Delete))
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	defer cancel()

	resp.Diagnostics.Append(r.definition.DeleteFromSifflet(ctx, r.clients, state)...)
}

func (r *Resource[M]) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	attribute := r.definition.ImportIDAttribute
	if attribute == "" {
		attribute = "id"
	}
	resource.ImportStatePassthroughID(ctx, path.Root(attribute), req, resp)
}

// withTimeout returns a context with the timeout of the model m (read with get) if it implements
// WithTimeouts, or the default timeout otherwise.
func withTimeout[M any](
	ctx context.Context,
	m *M,
	get func(timeouts.Value, context.Context, time.Duration) (time.Duration, diag.Diagnostics),
	defaultTimeout time.Duration,
) (context.Context, context.CancelFunc, diag.Diagnostics) {
	timeout := defaultTimeout
	if withTimeouts, ok := any(m).(WithTimeouts); ok {
		var diags diag.Diagnostics
		timeout, diags = get(withTimeouts.GetTimeouts(), ctx, defaultTimeout)
		if diags.HasError() {
			return ctx, func() {}, diags
		}
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	return ctx, cancel, nil
}

// copyTimeouts copies the timeouts of from into to, if M implements WithTimeouts.
//
// The timeouts attribute only exists in the Terraform configuration: the Sifflet API doesn't know about it, so
// the model returned by the definition functions (built from an API response) has empty timeouts. Without this
// copy, the state would lose the timeouts configured by the user, and every plan would show a diff to restore
// them.
func copyTimeouts[M any](to *M, from *M) {
	toWithTimeouts, ok := any(to).(WithTimeouts)
	if !ok {
		return
	}
	// to and from have the same type: from implements WithTimeouts too.
	fromWithTimeouts, _ := any(from).(WithTimeouts)
	toWithTimeouts.SetTimeouts(fromWithTimeouts.GetTimeouts())
}

// notImplemented reports a framework method called while the definition function it needs is nil.
func notImplemented(method string) diag.Diagnostic {
	return diag.NewErrorDiagnostic(
		"Operation not implemented",
		fmt.Sprintf("%s is not implemented for this resource. Please report this issue to the provider developers.", method),
	)
}
