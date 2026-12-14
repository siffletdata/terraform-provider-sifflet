package tfutils

import (
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// ParseUUID parses a string attribute holding a UUID, such as the ID of a resource.
func ParseUUID(v types.String) (uuid.UUID, diag.Diagnostics) {
	id, err := uuid.Parse(v.ValueString())
	if err != nil {
		return uuid.Nil, ErrToDiags("Could not parse ID as UUID", err)
	}
	return id, nil
}
