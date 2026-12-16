package source_v2

import (
	"strings"
	"testing"

	sifflet "terraform-provider-sifflet/internal/client"
)

func TestConnectionTestDiagnostics(t *testing.T) {
	status := func(s sifflet.PublicTestSourceConnectionResponseV2DtoStatus) *sifflet.PublicTestSourceConnectionResponseV2DtoStatus {
		return &s
	}
	messages := func(m ...string) *[]string { return &m }

	t.Run("success", func(t *testing.T) {
		diags := connectionTestDiagnostics(sifflet.PublicTestSourceConnectionResponseV2Dto{
			Status:          status(sifflet.PublicTestSourceConnectionResponseV2DtoStatusSUCCESS),
			SuccessMessages: messages("Schemas can be listed."),
		})
		if len(diags) != 0 {
			t.Errorf("expected no diagnostics, got %v", diags)
		}
	})

	t.Run("warning", func(t *testing.T) {
		diags := connectionTestDiagnostics(sifflet.PublicTestSourceConnectionResponseV2Dto{
			Status:          status(sifflet.PublicTestSourceConnectionResponseV2DtoStatusWARNING),
			WarningMessages: messages("timeout reached"),
		})
		if diags.HasError() || len(diags.Warnings()) != 1 || !strings.Contains(diags.Warnings()[0].Detail(), "- timeout reached") {
			t.Errorf("expected one warning, got %v", diags)
		}
	})

	t.Run("error", func(t *testing.T) {
		diags := connectionTestDiagnostics(sifflet.PublicTestSourceConnectionResponseV2Dto{
			Status:          status(sifflet.PublicTestSourceConnectionResponseV2DtoStatusERROR),
			ErrorMessages:   messages("Credentials are invalid.", "Schemas cannot be listed."),
			WarningMessages: messages("timeout reached"),
		})
		if !diags.HasError() {
			t.Fatalf("expected an error, got %v", diags)
		}
		detail := diags.Errors()[0].Detail()
		for _, want := range []string{"- Credentials are invalid.", "- Schemas cannot be listed.", "Warnings:\n- timeout reached"} {
			if !strings.Contains(detail, want) {
				t.Errorf("expected %q in %q", want, detail)
			}
		}
	})

	t.Run("error without message or status", func(t *testing.T) {
		diags := connectionTestDiagnostics(sifflet.PublicTestSourceConnectionResponseV2Dto{})
		if !diags.HasError() || !strings.Contains(diags.Errors()[0].Detail(), "without error message") {
			t.Errorf("expected an error, got %v", diags)
		}
	})
}
