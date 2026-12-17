package monitor

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func datasetRef(id, uri types.String) attr.Value {
	return types.ObjectValueMust(datasetReference.objectType().AttrTypes, map[string]attr.Value{"id": id, "uri": uri})
}

func TestDatasetsDefaultToTheReferencedDatasets(t *testing.T) {
	ctx := context.Background()
	nullDatasets := types.SetNull(datasetReference.objectType())

	// The nulls monitor references a dataset by ID, the joins by ID and by URI: each one is listed once.
	m := modelFromJSON(t, monitorBody(`{"kind": "NULLS", "field": `+field("email")+`, "nullValues": "NULL"}`))
	got, diags := planDatasets(ctx, nullDatasets, m)
	if diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	want := types.SetValueMust(datasetReference.objectType(), []attr.Value{
		datasetRef(types.StringValue(datasetID), types.StringNull()),
		datasetRef(types.StringNull(), types.StringValue(datasetURI)),
	})
	if !got.Equal(want) {
		t.Errorf("got %s, want %s", got, want)
	}

	// When datasets is set, it's kept as is.
	configured := types.SetValueMust(datasetReference.objectType(), []attr.Value{datasetRef(types.StringValue("other"), types.StringNull())})
	m.Datasets = configured
	if got, _ := planDatasets(ctx, configured, m); !got.Equal(configured) {
		t.Errorf("got %s, want the configured datasets %s", got, configured)
	}

	// Without any referenced dataset, datasets must be set.
	m = modelFromJSON(t, monitorBody(`{"kind": "SCHEMA_CHANGE"}`))
	m.Joins = types.ObjectNull(m.Joins.AttributeTypes(ctx))
	if _, diags := planDatasets(ctx, nullDatasets, m); !diags.HasError() {
		t.Errorf("expected an error when no dataset is referenced")
	}

	// An unknown reference makes the default value unknown.
	m.Joins = types.ObjectUnknown(m.Joins.AttributeTypes(ctx))
	if got, diags := planDatasets(ctx, nullDatasets, m); diags.HasError() || !got.IsUnknown() {
		t.Errorf("got %s (%v), want an unknown value", got, diags)
	}
}
