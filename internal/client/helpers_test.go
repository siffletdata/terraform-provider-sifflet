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
			body:       `{"title": "Bad Request", "detail": "name must not be blank"}`,
			wantDetail: "HTTP status code: 400. Details: Bad Request name must not be blank",
		},
		{
			name:       "title only",
			body:       `{"title": "Bad Request"}`,
			wantDetail: "HTTP status code: 400. Details: Bad Request ",
		},
		{
			name:       "detail only",
			body:       `{"detail": "name must not be blank"}`,
			wantDetail: "HTTP status code: 400. Details:  name must not be blank",
		},
		{
			name:       "not a problem",
			body:       `not json`,
			wantDetail: "HTTP status code: 400",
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
