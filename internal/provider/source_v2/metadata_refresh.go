package source_v2

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"terraform-provider-sifflet/internal/apicall"
	"terraform-provider-sifflet/internal/apiclients"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-framework/diag"
)

// This file holds the logic of the sifflet_source_v2_metadata_refresh resource that is independent from the
// Terraform plugin framework: reading the last metadata refresh of a source, deciding whether it is recent
// enough, triggering a new one and waiting for it.
//
// The public API exposes very little about metadata refreshes ("runs"):
//   - POST /v2/sources/{id}/run starts a refresh asynchronously, and returns no identifier for it.
//   - GET /v2/sources/{id} returns lastRun: the status (RUNNING, SUCCESS or FAILURE) and the creation time of the
//     latest refresh, aggregated over all subsources. It is null when the source never ran, and can still show the
//     previous refresh right after a refresh was triggered.
// The resource therefore doesn't track a specific refresh: it ensures the source has a recent successful one.

const (
	lastRunRunning = "RUNNING"
	lastRunSuccess = "SUCCESS"
	lastRunFailure = "FAILURE"
)

// lastRun is the last metadata refresh of a source, as returned by the API.
type lastRun struct {
	Status string
	// StartedAt is when the refresh was created (the API calls it "timestamp").
	StartedAt time.Time
}

func (r *lastRun) String() string {
	if r == nil {
		return "never refreshed"
	}
	return fmt.Sprintf("%s, started at %s", r.Status, r.StartedAt.UTC().Format(time.RFC3339))
}

// refreshAPI is the part of the Sifflet API used by the resource. It is an interface so that the logic can be
// tested without an HTTP server.
type refreshAPI interface {
	// getLastRun returns the last metadata refresh of the source (nil if the source never ran). found is false
	// when the source doesn't exist.
	getLastRun(ctx context.Context) (run *lastRun, found bool, diags diag.Diagnostics)
	// triggerRefresh starts a metadata refresh of the source.
	triggerRefresh(ctx context.Context) diag.Diagnostics
}

type httpRefreshAPI struct {
	clients  *apiclients.HttpClients
	sourceID uuid.UUID
}

func (a httpRefreshAPI) getLastRun(ctx context.Context) (*lastRun, bool, diag.Diagnostics) {
	source, status, diags := apicall.Do[json.RawMessage](ctx, "Unable to read source",
		func() (*http.Response, error) { return a.clients.Client.PublicGetSourceV2(ctx, a.sourceID) })
	if status == http.StatusNotFound {
		return nil, false, nil
	}
	if diags.HasError() {
		return nil, true, diags
	}
	run, diags := parseLastRun(source)
	return run, true, diags
}

func (a httpRefreshAPI) triggerRefresh(ctx context.Context) diag.Diagnostics {
	_, diags := apicall.DoNoContent(ctx, "Unable to trigger a metadata refresh of the source",
		func() (*http.Response, error) { return a.clients.Client.PublicRunSourceV2(ctx, a.sourceID) })
	return diags
}

// parseLastRun extracts the lastRun field from a GET /v2/sources/{id} response. The response is decoded as raw
// JSON, as the generated client struggles with the polymorphic source DTOs (see source_v2_resource.go).
func parseLastRun(source []byte) (*lastRun, diag.Diagnostics) {
	var diags diag.Diagnostics
	var dto struct {
		LastRun *struct {
			Status    string `json:"status"`
			Timestamp string `json:"timestamp"`
		} `json:"lastRun"`
	}
	if err := json.Unmarshal(source, &dto); err != nil {
		diags.AddError("Unable to read source", fmt.Sprintf("Could not decode the last run of the source: %s", err))
		return nil, diags
	}
	if dto.LastRun == nil {
		return nil, diags
	}
	startedAt, err := time.Parse(time.RFC3339, dto.LastRun.Timestamp)
	if err != nil {
		diags.AddError("Unable to read source", fmt.Sprintf("Could not parse the timestamp of the last run of the source (%q): %s", dto.LastRun.Timestamp, err))
		return nil, diags
	}
	return &lastRun{Status: dto.LastRun.Status, StartedAt: startedAt}, diags
}

// staleReason returns why the last refresh doesn't satisfy maxAge at time now, or "" if it does.
//
// A refresh in progress is never stale: it is adopted (waited for) rather than replaced by a new one.
func staleReason(run *lastRun, maxAge time.Duration, now time.Time) string {
	switch {
	case run == nil:
		return "the source has never been refreshed"
	case run.Status == lastRunRunning:
		return ""
	case run.Status != lastRunSuccess:
		return fmt.Sprintf("the last metadata refresh did not succeed (%s)", run)
	case now.Sub(run.StartedAt) > maxAge:
		return fmt.Sprintf("the last metadata refresh started more than %s ago (%s)", maxAge, run)
	default:
		return ""
	}
}

// pollInterval returns the delay before the n-th poll (starting at 0) of the source status.
// It's a variable so that tests can make it shorter.
var pollInterval = func(n int) time.Duration {
	d := 5 * time.Second
	for i := 0; i < n && d < 30*time.Second; i++ {
		d = d * 3 / 2
	}
	return min(d, 30*time.Second)
}

// terminalPollsRequired is the number of consecutive polls in which a refresh must be finished before it's
// considered finished. lastRun aggregates the runs of all subsources, which are created one after the other at the
// start of a refresh: while a refresh starts, lastRun could briefly show a finished subsource run before the runs of
// the other subsources are created.
const terminalPollsRequired = 2

type ensureRefreshOptions struct {
	sourceID string
	// maxAge, if non-zero, lets a successful refresh that started within maxAge satisfy the resource without
	// triggering a new one.
	maxAge time.Duration
	wait   bool
	now    func() time.Time
}

// ensureRecentRefresh makes sure the source has a recent metadata refresh:
//   - if maxAge is set and the last refresh succeeded within maxAge, it does nothing.
//   - if a refresh is in progress, it adopts it instead of triggering a new one.
//   - otherwise it triggers a new refresh.
//
// Then, if opts.wait is set, it waits until that refresh finishes and reports an error if it failed.
// It returns the last refresh known at the end.
func ensureRecentRefresh(ctx context.Context, api refreshAPI, opts ensureRefreshOptions) (*lastRun, diag.Diagnostics) {
	var diags diag.Diagnostics

	before, found, ds := api.getLastRun(ctx)
	diags.Append(ds...)
	if diags.HasError() {
		return nil, diags
	}
	if !found {
		diags.AddError("Source not found", fmt.Sprintf("Source %s does not exist.", opts.sourceID))
		return nil, diags
	}

	if opts.maxAge != 0 && before != nil && before.Status == lastRunSuccess && staleReason(before, opts.maxAge, opts.now()) == "" {
		// The last refresh is recent enough.
		return before, diags
	}

	// isOurs tells whether a refresh read after this point is the one to wait for.
	var isOurs func(run *lastRun) bool
	if before != nil && before.Status == lastRunRunning {
		// Adopt the refresh in progress (or any later one).
		isOurs = func(run *lastRun) bool { return run != nil && !run.StartedAt.Before(before.StartedAt) }
	} else {
		diags.Append(api.triggerRefresh(ctx)...)
		if diags.HasError() {
			return nil, diags
		}
		// The new refresh is created asynchronously: until it is, lastRun still shows the previous one.
		isOurs = func(run *lastRun) bool { return run != nil && (before == nil || run.StartedAt.After(before.StartedAt)) }
	}

	if !opts.wait {
		run, _, ds := api.getLastRun(ctx)
		diags.Append(ds...)
		return run, diags
	}

	current := before
	terminalPolls := 0
	for n := 0; ; n++ {
		select {
		case <-ctx.Done():
			diags.AddError("Timed out waiting for the metadata refresh", timeoutDetail(ctx, current, isOurs(current)))
			return nil, diags
		case <-time.After(pollInterval(n)):
		}

		run, found, ds := api.getLastRun(ctx)
		if ctx.Err() != nil {
			// The poll was interrupted by the timeout: report the timeout rather than the failed API call.
			continue
		}
		diags.Append(ds...)
		if diags.HasError() {
			return nil, diags
		}
		if !found {
			diags.AddError("Source not found", fmt.Sprintf("Source %s was deleted while waiting for its metadata refresh.", opts.sourceID))
			return nil, diags
		}
		current = run

		if !isOurs(run) || run.Status == lastRunRunning {
			terminalPolls = 0
			continue
		}
		terminalPolls++
		if terminalPolls < terminalPollsRequired {
			continue
		}

		if run.Status != lastRunSuccess {
			diags.AddError("Metadata refresh failed", fmt.Sprintf(
				"The metadata refresh of source %s failed (%s).\n\n"+
					"The Sifflet API does not expose the cause of the failure: check the source in the Sifflet UI (Integrations > Sources) for details.",
				opts.sourceID, run))
			return nil, diags
		}
		return run, diags
	}
}

func timeoutDetail(ctx context.Context, current *lastRun, started bool) string {
	cause := ctx.Err()
	if errors.Is(cause, context.DeadlineExceeded) {
		cause = errors.New("the create timeout was reached")
	}
	var state string
	if started {
		state = fmt.Sprintf("The metadata refresh is still in progress (%s).", current)
	} else {
		state = fmt.Sprintf("The new metadata refresh had not started yet: the last refresh of the source is the previous one (%s).\n\n"+
			"Before refreshing a source, Sifflet lists its subsources (databases, schemas, projects, etc. depending on the source type). "+
			"If this listing fails (for instance because the credentials are invalid, or the source can't be reached), and the source was never refreshed "+
			"successfully, the metadata refresh never starts, and the Sifflet API doesn't report this error: check the source in the Sifflet UI.", current)
	}
	return fmt.Sprintf("%s. %s\n\n"+
		"The Sifflet API can't cancel a metadata refresh: it keeps running in Sifflet. "+
		"Increase the create timeout (timeouts.create) if refreshes of this source take longer.", cause, state)
}
