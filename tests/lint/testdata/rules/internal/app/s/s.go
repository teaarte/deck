package s

import "deck2/internal/registry"

var a = registry.Read("rows_list", "Rows", "Rows.", registry.Everyone, nil).On("x")
var b = registry.Read("rows_list", "Rows", "Rows.", registry.Everyone, nil).On("x").Brief("id")
var c = registry.Read("own_list", "Own", "Own.", registry.OwnerOnly, nil)
var d = registry.Read("row_get", "Row", "Row.", registry.Everyone, nil)
var e = registry.Read[int, int]("typed_list", "Typed", "Typed.", registry.OwnerSide, nil)
