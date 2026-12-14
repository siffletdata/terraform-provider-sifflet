package tfutils

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestObjectTypeOf(t *testing.T) {
	objectType := types.ObjectType{AttrTypes: map[string]attr.Type{"name": types.StringType}}
	for _, typ := range []attr.Type{
		objectType,
		types.ListType{ElemType: objectType},
		types.SetType{ElemType: objectType},
	} {
		if got := ObjectTypeOf(typ); !got.Equal(objectType) {
			t.Errorf("ObjectTypeOf(%s) = %s, want %s", typ, got, objectType)
		}
	}
}

func TestObjectTypeOfPanicsWithoutObjects(t *testing.T) {
	for _, typ := range []attr.Type{types.StringType, types.ListType{ElemType: types.StringType}} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("ObjectTypeOf(%s) didn't panic", typ)
				}
			}()
			ObjectTypeOf(typ)
		}()
	}
}
