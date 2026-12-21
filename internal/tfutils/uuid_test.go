package tfutils

import (
	"testing"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestParseUUID(t *testing.T) {
	valid := uuid.New()

	tests := []struct {
		name    string
		value   types.String
		want    uuid.UUID
		wantErr bool
	}{
		{name: "valid", value: types.StringValue(valid.String()), want: valid},
		{name: "invalid", value: types.StringValue("not-a-uuid"), want: uuid.Nil, wantErr: true},
		{name: "empty", value: types.StringValue(""), want: uuid.Nil, wantErr: true},
		{name: "null", value: types.StringNull(), want: uuid.Nil, wantErr: true},
		{name: "unknown", value: types.StringUnknown(), want: uuid.Nil, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, diags := ParseUUID(tt.value)
			if diags.HasError() != tt.wantErr {
				t.Fatalf("ParseUUID(%v) diags = %v, wantErr %v", tt.value, diags, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("ParseUUID(%v) = %v, want %v", tt.value, got, tt.want)
			}
		})
	}
}
