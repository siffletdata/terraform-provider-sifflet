package source_v2

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/diag"
)

var t0 = time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)

func run(status string, startedAt time.Time) *lastRun {
	return &lastRun{Status: status, StartedAt: startedAt}
}

// fakeRefreshAPI returns the successive lastRun values of runs, one per call to getLastRun (the last one is
// repeated). Once a refresh is triggered, it switches to afterTrigger.
type fakeRefreshAPI struct {
	runs         []*lastRun
	afterTrigger []*lastRun
	notFound     bool
	triggered    int
	reads        int
}

func (f *fakeRefreshAPI) getLastRun(context.Context) (*lastRun, bool, diag.Diagnostics) {
	if f.notFound {
		return nil, false, nil
	}
	f.reads++
	runs := f.runs
	if len(runs) == 0 {
		return nil, true, nil
	}
	r := runs[0]
	if len(runs) > 1 {
		f.runs = runs[1:]
	}
	return r, true, nil
}

func (f *fakeRefreshAPI) triggerRefresh(context.Context) diag.Diagnostics {
	f.triggered++
	f.runs = f.afterTrigger
	return nil
}

func fastPolls(t *testing.T) {
	t.Helper()
	previous := pollInterval
	pollInterval = func(int) time.Duration { return time.Millisecond }
	t.Cleanup(func() { pollInterval = previous })
}

func opts(maxAge time.Duration, wait bool) ensureRefreshOptions {
	return ensureRefreshOptions{sourceID: "source", maxAge: maxAge, wait: wait, now: func() time.Time { return t0 }}
}

func requireErrorContaining(t *testing.T, diags diag.Diagnostics, substr string) {
	t.Helper()
	if !diags.HasError() {
		t.Fatalf("expected an error containing %q, got none", substr)
	}
	for _, d := range diags.Errors() {
		if strings.Contains(d.Summary()+" "+d.Detail(), substr) {
			return
		}
	}
	t.Fatalf("expected an error containing %q, got %v", substr, diags)
}

func requireNoErrors(t *testing.T, diags diag.Diagnostics) {
	t.Helper()
	if diags.HasError() {
		t.Fatalf("unexpected error: %v", diags)
	}
}

func TestEnsureRecentRefresh(t *testing.T) {
	ctx := context.Background()
	fastPolls(t)

	t.Run("triggers a refresh and waits for the new one to succeed", func(t *testing.T) {
		previous := run(lastRunSuccess, t0.Add(-48*time.Hour))
		api := &fakeRefreshAPI{
			runs: []*lastRun{previous},
			afterTrigger: []*lastRun{
				previous, // the new refresh isn't visible yet
				run(lastRunRunning, t0),
				run(lastRunSuccess, t0),
			},
		}
		got, diags := ensureRecentRefresh(ctx, api, opts(0, true))
		requireNoErrors(t, diags)
		if api.triggered != 1 {
			t.Errorf("expected one trigger, got %d", api.triggered)
		}
		if *got != *run(lastRunSuccess, t0) {
			t.Errorf("unexpected run %v", got)
		}
	})

	t.Run("triggers a refresh of a source that never ran", func(t *testing.T) {
		api := &fakeRefreshAPI{afterTrigger: []*lastRun{nil, run(lastRunSuccess, t0)}}
		got, diags := ensureRecentRefresh(ctx, api, opts(0, true))
		requireNoErrors(t, diags)
		if api.triggered != 1 || got == nil || got.Status != lastRunSuccess {
			t.Errorf("unexpected result %v (%d triggers)", got, api.triggered)
		}
	})

	t.Run("ignores a finished refresh seen only once", func(t *testing.T) {
		// A subsource run finishes before the runs of the other subsources are created.
		api := &fakeRefreshAPI{afterTrigger: []*lastRun{
			run(lastRunSuccess, t0),
			run(lastRunRunning, t0.Add(time.Second)),
			run(lastRunFailure, t0.Add(time.Second)),
		}}
		_, diags := ensureRecentRefresh(ctx, api, opts(0, true))
		requireErrorContaining(t, diags, "Metadata refresh failed")
	})

	t.Run("reports a failed refresh", func(t *testing.T) {
		api := &fakeRefreshAPI{afterTrigger: []*lastRun{run(lastRunRunning, t0), run(lastRunFailure, t0)}}
		_, diags := ensureRecentRefresh(ctx, api, opts(0, true))
		requireErrorContaining(t, diags, "FAILURE, started at 2026-12-16T10:00:00Z")
	})

	t.Run("doesn't take the previous failed refresh for the new one", func(t *testing.T) {
		previous := run(lastRunFailure, t0.Add(-time.Hour))
		api := &fakeRefreshAPI{
			runs:         []*lastRun{previous},
			afterTrigger: []*lastRun{previous, previous, previous, run(lastRunSuccess, t0)},
		}
		_, diags := ensureRecentRefresh(ctx, api, opts(0, true))
		requireNoErrors(t, diags)
	})

	t.Run("adopts a refresh in progress", func(t *testing.T) {
		inProgress := run(lastRunRunning, t0.Add(-72*time.Hour))
		api := &fakeRefreshAPI{runs: []*lastRun{inProgress, inProgress, run(lastRunSuccess, inProgress.StartedAt)}}
		got, diags := ensureRecentRefresh(ctx, api, opts(time.Hour, true))
		requireNoErrors(t, diags)
		if api.triggered != 0 {
			t.Errorf("expected no trigger, got %d", api.triggered)
		}
		if got.Status != lastRunSuccess {
			t.Errorf("unexpected run %v", got)
		}
	})

	t.Run("does nothing when the last refresh succeeded within max_age", func(t *testing.T) {
		recent := run(lastRunSuccess, t0.Add(-time.Hour))
		api := &fakeRefreshAPI{runs: []*lastRun{recent}}
		got, diags := ensureRecentRefresh(ctx, api, opts(2*time.Hour, true))
		requireNoErrors(t, diags)
		if api.triggered != 0 || got != recent {
			t.Errorf("unexpected result %v (%d triggers)", got, api.triggered)
		}
	})

	t.Run("triggers a refresh when the last refresh is older than max_age", func(t *testing.T) {
		api := &fakeRefreshAPI{
			runs:         []*lastRun{run(lastRunSuccess, t0.Add(-3*time.Hour))},
			afterTrigger: []*lastRun{run(lastRunSuccess, t0)},
		}
		_, diags := ensureRecentRefresh(ctx, api, opts(2*time.Hour, true))
		requireNoErrors(t, diags)
		if api.triggered != 1 {
			t.Errorf("expected one trigger, got %d", api.triggered)
		}
	})

	t.Run("triggers a refresh when the last refresh within max_age failed", func(t *testing.T) {
		api := &fakeRefreshAPI{
			runs:         []*lastRun{run(lastRunFailure, t0.Add(-time.Minute))},
			afterTrigger: []*lastRun{run(lastRunSuccess, t0)},
		}
		_, diags := ensureRecentRefresh(ctx, api, opts(2*time.Hour, true))
		requireNoErrors(t, diags)
		if api.triggered != 1 {
			t.Errorf("expected one trigger, got %d", api.triggered)
		}
	})

	t.Run("doesn't wait when wait is false", func(t *testing.T) {
		api := &fakeRefreshAPI{afterTrigger: []*lastRun{run(lastRunRunning, t0)}}
		got, diags := ensureRecentRefresh(ctx, api, opts(0, false))
		requireNoErrors(t, diags)
		if api.triggered != 1 || got.Status != lastRunRunning || api.reads != 2 {
			t.Errorf("unexpected result %v (%d triggers, %d reads)", got, api.triggered, api.reads)
		}
	})

	t.Run("reports a missing source", func(t *testing.T) {
		_, diags := ensureRecentRefresh(ctx, &fakeRefreshAPI{notFound: true}, opts(0, true))
		requireErrorContaining(t, diags, "does not exist")
	})

	t.Run("times out while the refresh is in progress", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
		defer cancel()
		api := &fakeRefreshAPI{afterTrigger: []*lastRun{run(lastRunRunning, t0)}}
		_, diags := ensureRecentRefresh(ctx, api, opts(0, true))
		requireErrorContaining(t, diags, "still in progress")
	})

	t.Run("times out before the refresh starts", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
		defer cancel()
		previous := run(lastRunSuccess, t0.Add(-time.Hour))
		api := &fakeRefreshAPI{runs: []*lastRun{previous}, afterTrigger: []*lastRun{previous}}
		_, diags := ensureRecentRefresh(ctx, api, opts(0, true))
		requireErrorContaining(t, diags, "had not started yet")
	})
}

func TestStaleReason(t *testing.T) {
	maxAge := 24 * time.Hour
	tests := []struct {
		name  string
		run   *lastRun
		stale bool
	}{
		{"never refreshed", nil, true},
		{"recent success", run(lastRunSuccess, t0.Add(-time.Hour)), false},
		{"old success", run(lastRunSuccess, t0.Add(-25*time.Hour)), true},
		{"recent failure", run(lastRunFailure, t0.Add(-time.Hour)), true},
		{"old refresh in progress", run(lastRunRunning, t0.Add(-48*time.Hour)), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reason := staleReason(tt.run, maxAge, t0)
			if (reason != "") != tt.stale {
				t.Errorf("expected stale=%v, got reason %q", tt.stale, reason)
			}
		})
	}
}

func TestParseLastRun(t *testing.T) {
	got, diags := parseLastRun([]byte(`{"id":"x","type":"SNOWFLAKE","lastRun":{"status":"SUCCESS","timestamp":"2026-12-16T10:00:00Z"}}`))
	requireNoErrors(t, diags)
	if *got != *run(lastRunSuccess, t0) {
		t.Errorf("unexpected run %v", got)
	}

	got, diags = parseLastRun([]byte(`{"id":"x","type":"SNOWFLAKE","lastRun":null}`))
	requireNoErrors(t, diags)
	if got != nil {
		t.Errorf("expected no run, got %v", got)
	}

	_, diags = parseLastRun([]byte(`{"lastRun":{"status":"SUCCESS","timestamp":"yesterday"}}`))
	requireErrorContaining(t, diags, "Could not parse the timestamp")
}
