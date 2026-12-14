package parameters_v2

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestTypeOf(t *testing.T) {
	parametersAttrTypes := attributeTypes(Schema())
	dbtAttrTypes := attributeTypes(registry["dbt"].schema())
	parametersWithDbt := func(dbt types.Object) types.Object {
		values := map[string]attr.Value{"source_type": types.StringUnknown()}
		for name, attrType := range parametersAttrTypes {
			if objectType, ok := attrType.(types.ObjectType); ok {
				values[name] = types.ObjectNull(objectType.AttrTypes)
			}
		}
		values["dbt"] = dbt
		return types.ObjectValueMust(parametersAttrTypes, values)
	}

	tests := []struct {
		desc     string
		params   types.Object
		wantType string
		wantOk   bool
	}{
		{
			desc: "block set",
			params: parametersWithDbt(types.ObjectValueMust(dbtAttrTypes, map[string]attr.Value{
				"project_name": types.StringValue("project"), "target": types.StringUnknown(),
			})),
			wantType: "dbt",
			wantOk:   true,
		},
		{desc: "block unknown", params: parametersWithDbt(types.ObjectUnknown(dbtAttrTypes)), wantType: "dbt", wantOk: false},
		{desc: "no block set", params: parametersWithDbt(types.ObjectNull(dbtAttrTypes))},
		{desc: "parameters unknown", params: types.ObjectUnknown(parametersAttrTypes)},
	}
	for _, tt := range tests {
		t.Run(tt.desc, func(t *testing.T) {
			gotType, gotOk := TypeOf(tt.params)
			if gotOk != tt.wantOk || (gotOk && gotType != tt.wantType) {
				t.Errorf("TypeOf() = %q, %v; want %q, %v", gotType, gotOk, tt.wantType, tt.wantOk)
			}
		})
	}
}
