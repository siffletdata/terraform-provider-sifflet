package tfutils

import (
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// ObjectTypeOf returns the type of the objects held by a value of type t: t itself if it's an object type, or the type
// of the elements of a list or a set of objects.
//
// Use it to derive the types of nested objects from the schema rather than repeating them by hand, for instance
// ObjectTypeOf(resourceSchema.Attributes["permissions"].GetType()).
// It panics when t holds no objects, which is a bug in the provider.
func ObjectTypeOf(t attr.Type) types.ObjectType {
	elemType := t
	switch collectionType := t.(type) {
	case types.ListType:
		elemType = collectionType.ElemType
	case types.SetType:
		elemType = collectionType.ElemType
	}
	objectType, ok := elemType.(types.ObjectType)
	if !ok {
		panic(fmt.Sprintf("%s doesn't hold objects", t))
	}
	return objectType
}
