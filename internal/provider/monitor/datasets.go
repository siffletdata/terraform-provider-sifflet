package monitor

import (
	"context"
	"slices"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

// The API requires the list of the datasets of the monitor, even when they're already referenced in the
// parameters or in the joins. In Terraform, datasets defaults to the datasets referenced there.

// planDatasets sets the planned value of datasets when it's omitted from the configuration.
func planDatasets(ctx context.Context, config attr.Value, plan monitorModel) (types.Set, diag.Diagnostics) {
	if !config.IsNull() {
		return plan.Datasets, nil
	}
	datasets := referencedDatasets(ctx, plan.Parameters, plan.Joins)
	if !datasets.IsUnknown() && len(datasets.Elements()) == 0 {
		return datasets, diag.Diagnostics{diag.NewAttributeErrorDiagnostic(path.Root("datasets"), "Missing datasets",
			"The parameters of the monitor don't reference any dataset, so `datasets` must be set.")}
	}
	return datasets, nil
}

// referencedDatasets returns the datasets referenced in the given values, without duplicates. It's unknown if
// some of the values that may reference a dataset are unknown.
func referencedDatasets(ctx context.Context, values ...attr.Value) types.Set {
	datasetType := datasetReference.objectType()
	var datasets []attr.Value
	unknown := false

	var walk func(value attr.Value)
	walk = func(value attr.Value) {
		if value.IsNull() {
			return
		}
		if value.IsUnknown() {
			switch value.Type(ctx).(type) {
			case basetypes.ObjectType, basetypes.ListType, basetypes.SetType:
				unknown = true
			}
			return
		}
		switch value := value.(type) {
		case basetypes.ObjectValue:
			if value.Type(ctx).Equal(datasetType) {
				if !slices.ContainsFunc(datasets, value.Equal) {
					datasets = append(datasets, value)
				}
				return
			}
			for _, attribute := range value.Attributes() {
				walk(attribute)
			}
		case basetypes.ListValue:
			for _, element := range value.Elements() {
				walk(element)
			}
		case basetypes.SetValue:
			for _, element := range value.Elements() {
				walk(element)
			}
		}
	}
	for _, value := range values {
		walk(value)
	}

	if unknown {
		return types.SetUnknown(datasetType)
	}
	return types.SetValueMust(datasetType, datasets)
}
