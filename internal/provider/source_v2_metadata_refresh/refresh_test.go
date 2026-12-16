package source_v2_metadata_refresh

import (
	"testing"
	"time"
)

func TestParseLastRun(t *testing.T) {
	got, diags := parseLastRun([]byte(`{"id":"x","type":"SNOWFLAKE","lastRun":{"status":"SUCCESS","timestamp":"2026-12-16T10:00:00Z"}}`))
	if diags.HasError() {
		t.Fatalf("unexpected error: %v", diags)
	}
	want := lastRun{Status: lastRunSuccess, StartedAt: time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)}
	if got == nil || *got != want {
		t.Errorf("unexpected run %v", got)
	}

	got, diags = parseLastRun([]byte(`{"id":"x","type":"SNOWFLAKE","lastRun":null}`))
	if diags.HasError() || got != nil {
		t.Errorf("expected no run, got %v (%v)", got, diags)
	}

	_, diags = parseLastRun([]byte(`{"lastRun":{"status":"SUCCESS","timestamp":"yesterday"}}`))
	if !diags.HasError() {
		t.Error("expected an error for an invalid timestamp")
	}
}

func TestSucceededAfter(t *testing.T) {
	t0 := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	tests := []struct {
		name string
		run  *lastRun
		want bool
	}{
		{"never refreshed", nil, false},
		{"success after", &lastRun{Status: lastRunSuccess, StartedAt: t0.Add(time.Minute)}, true},
		{"success before", &lastRun{Status: lastRunSuccess, StartedAt: t0.Add(-time.Minute)}, false},
		{"failure after", &lastRun{Status: "FAILURE", StartedAt: t0.Add(time.Minute)}, false},
		{"running after", &lastRun{Status: lastRunRunning, StartedAt: t0.Add(time.Minute)}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := succeededAfter(tt.run, t0); got != tt.want {
				t.Errorf("expected %v, got %v", tt.want, got)
			}
		})
	}
}
