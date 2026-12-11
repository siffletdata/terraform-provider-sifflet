package client

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/diag"
)

func TestHandleHttpErrorAsProblem(t *testing.T) {
	tests := []struct {
		name       string
		body       string
		wantDetail string
	}{
		{
			name:       "title and detail",
			body:       `{"title": "Bad Request", "status": 400, "detail": "name must not be blank"}`,
			wantDetail: "HTTP status code: 400 (Bad Request). Details: name must not be blank.",
		},
		{
			name:       "detail already ends with a period",
			body:       `{"title": "Bad Request", "status": 400, "detail": "name must not be blank."}`,
			wantDetail: "HTTP status code: 400 (Bad Request). Details: name must not be blank.",
		},
		{
			name:       "title only",
			body:       `{"title": "Bad Request"}`,
			wantDetail: "HTTP status code: 400 (Bad Request)",
		},
		{
			name:       "detail only: falls back to the HTTP reason phrase",
			body:       `{"detail": "name must not be blank"}`,
			wantDetail: "HTTP status code: 400 (Bad Request). Details: name must not be blank.",
		},
		{
			// Spring's default error body, returned e.g. for unknown routes.
			name:       "Spring error body",
			body:       `{"timestamp": 1797238488589, "status": 400, "error": "Bad Request", "path": "/v1/foo"}`,
			wantDetail: "HTTP status code: 400 (Bad Request)",
		},
		{
			name:       "not a problem",
			body:       `not json`,
			wantDetail: "HTTP status code: 400 (Bad Request)",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var diags diag.Diagnostics
			HandleHttpErrorAsProblem(context.Background(), &diags, "Unable to do the thing", 400, []byte(tt.body))

			if len(diags) != 1 {
				t.Fatalf("expected exactly one diagnostic, got %d: %v", len(diags), diags)
			}
			if got := diags[0].Summary(); got != "Unable to do the thing" {
				t.Errorf("summary: got %q", got)
			}
			if got := diags[0].Detail(); got != tt.wantDetail {
				t.Errorf("detail: got %q, want %q", got, tt.wantDetail)
			}
		})
	}
}
