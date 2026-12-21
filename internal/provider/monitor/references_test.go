package monitor

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestExactlyOneOf(t *testing.T) {
	attributeTypes := map[string]attr.Type{"id": types.StringType, "uri": types.StringType}
	tests := []struct {
		name    string
		id, uri types.String
		wantErr bool
	}{
		{"id", types.StringValue("x"), types.StringNull(), false},
		{"uri", types.StringNull(), types.StringValue("x"), false},
		{"both", types.StringValue("x"), types.StringValue("y"), true},
		{"none", types.StringNull(), types.StringNull(), true},
		{"unknown", types.StringUnknown(), types.StringValue("y"), false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			value := types.ObjectValueMust(attributeTypes, map[string]attr.Value{"id": test.id, "uri": test.uri})
			resp := validator.ObjectResponse{}
			exactlyOneOf("id", "uri").ValidateObject(context.Background(), validator.ObjectRequest{ConfigValue: value}, &resp)
			if resp.Diagnostics.HasError() != test.wantErr {
				t.Errorf("got diagnostics %v, want error: %t", resp.Diagnostics, test.wantErr)
			}
		})
	}
}
