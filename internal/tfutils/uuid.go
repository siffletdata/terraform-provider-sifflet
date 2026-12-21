package tfutils

import (
	"fmt"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// ParseUUID parses a Terraform string value as a UUID.
// It returns an error diagnostic if the value isn't a valid UUID (including when it's null or unknown).
func ParseUUID(v types.String) (uuid.UUID, diag.Diagnostics) {
	id, err := uuid.Parse(v.ValueString())
	if err != nil {
		return uuid.Nil, diag.Diagnostics{
			diag.NewErrorDiagnostic(
				"Could not parse ID as UUID",
				fmt.Sprintf("%q is not a valid UUID: %s", v.ValueString(), err),
			),
		}
	}
	return id, diag.Diagnostics{}
}
