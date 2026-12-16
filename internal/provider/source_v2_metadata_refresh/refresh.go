package source_v2_metadata_refresh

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

const (
	lastRunRunning = "RUNNING"
	lastRunSuccess = "SUCCESS"
)

// lastRun is the last metadata refresh of a source, as returned by GET /v2/sources/{id}. The API aggregates the
// refreshes of all the subsources of the source.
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

// getLastRun returns the last metadata refresh of the source (nil if the source never ran). found is false when
// the source doesn't exist.
func getLastRun(ctx context.Context, clients *apiclients.HttpClients, sourceID uuid.UUID) (run *lastRun, found bool, diags diag.Diagnostics) {
	source, status, diags := apicall.Do[json.RawMessage](ctx, "Unable to read source",
		func() (*http.Response, error) { return clients.Client.PublicGetSourceV2(ctx, sourceID) })
	if status == http.StatusNotFound {
		return nil, false, nil
	}
	if diags.HasError() {
		return nil, true, diags
	}
	run, diags = parseLastRun(source)
	return run, true, diags
}

// parseLastRun extracts the lastRun field from a GET /v2/sources/{id} response. The response is decoded as raw
// JSON, as the generated client struggles with the polymorphic source DTOs.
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

func triggerRefresh(ctx context.Context, clients *apiclients.HttpClients, sourceID uuid.UUID) diag.Diagnostics {
	_, diags := apicall.DoNoContent(ctx, "Unable to trigger a metadata refresh of the source",
		func() (*http.Response, error) { return clients.Client.PublicRunSourceV2(ctx, sourceID) })
	return diags
}

// pollInterval returns the delay before the n-th poll (starting at 0) of the source status.
func pollInterval(n int) time.Duration {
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

// succeededAfter tells whether run is a successful refresh that started after t.
func succeededAfter(run *lastRun, t time.Time) bool {
	return run != nil && run.Status == lastRunSuccess && run.StartedAt.After(t)
}

// refreshSource ensures that the source has a metadata refresh. If refreshedAfter is set and the last refresh of the
// source succeeded and started after it, there's nothing to do. Otherwise, it triggers a refresh, or adopts the
// refresh in progress if there is one. If wait is set, it then waits until that refresh finishes, and reports an
// error if it failed. It returns the last refresh known at the end.
func refreshSource(ctx context.Context, clients *apiclients.HttpClients, sourceID uuid.UUID, refreshedAfter *time.Time, wait bool) (*lastRun, diag.Diagnostics) {
	var diags diag.Diagnostics

	before, found, ds := getLastRun(ctx, clients, sourceID)
	diags.Append(ds...)
	if diags.HasError() {
		return nil, diags
	}
	if !found {
		diags.AddError("Source not found", fmt.Sprintf("Source %s does not exist.", sourceID))
		return nil, diags
	}

	if refreshedAfter != nil && succeededAfter(before, *refreshedAfter) {
		return before, diags
	}

	// isOurs tells whether a refresh read after this point is the one to wait for. The API doesn't identify
	// refreshes, and creates them asynchronously: until the new refresh is created, lastRun still shows the previous
	// one.
	var isOurs func(run *lastRun) bool
	if before != nil && before.Status == lastRunRunning {
		isOurs = func(run *lastRun) bool { return run != nil && !run.StartedAt.Before(before.StartedAt) }
	} else {
		diags.Append(triggerRefresh(ctx, clients, sourceID)...)
		if diags.HasError() {
			return nil, diags
		}
		isOurs = func(run *lastRun) bool { return run != nil && (before == nil || run.StartedAt.After(before.StartedAt)) }
	}

	if !wait {
		run, _, ds := getLastRun(ctx, clients, sourceID)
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

		run, found, ds := getLastRun(ctx, clients, sourceID)
		if ctx.Err() != nil {
			// The poll was interrupted by the timeout: report the timeout rather than the failed API call.
			continue
		}
		diags.Append(ds...)
		if diags.HasError() {
			return nil, diags
		}
		if !found {
			diags.AddError("Source not found", fmt.Sprintf("Source %s was deleted while waiting for its metadata refresh.", sourceID))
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
					"For details, check the Source Details of the source, in Integrations > Sources in the Sifflet UI.",
				sourceID, run))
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
		state = fmt.Sprintf("The metadata refresh is still in progress (%s), and keeps running in Sifflet. "+
			"Increase the create timeout (timeouts.create) if metadata refreshes of this source take longer.", current)
	} else {
		state = fmt.Sprintf("The metadata refresh had not started yet: the last refresh of the source is the previous one (%s).\n\n"+
			"If Sifflet can't load the list of assets of a source that was never refreshed successfully (for example, because the credentials "+
			"are invalid), its metadata refresh never starts: check the Source Details of the source, in Integrations > Sources in the Sifflet UI.", current)
	}
	return fmt.Sprintf("%s. %s", cause, state)
}
