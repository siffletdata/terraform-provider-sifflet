package tfutils

import (
	"testing"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestParseUUID(t *testing.T) {
	want := uuid.MustParse("2d8c8a4e-3b5c-4f3e-9b8a-1c2d3e4f5a6b")
	got, diags := ParseUUID(types.StringValue(want.String()))
	if diags.HasError() || got != want {
		t.Errorf("ParseUUID() = %v, %v; want %v", got, diags, want)
	}

	_, diags = ParseUUID(types.StringValue("not-a-uuid"))
	if !diags.HasError() {
		t.Errorf("ParseUUID() of an invalid UUID returned no error")
	}
}
