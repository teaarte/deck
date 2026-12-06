package screen

import "deck2/internal/protocol"

func data(r *renderer, items []map[string]any) any {
	out := map[string]any{"state": "ready"}
	out["value"] = map[string]interface{}{"fields": items}
	rows := []map[string]any{{"id": 1, "cells": items}}
	d := protocol.Data{"state": "empty"}
	v := protocol.Value(map[string]any{"x": 1})
	r.eval("len(rows)", map[string]any{"rows": items})
	f := protocol.Form{Values: map[string]any{"project": "p"}}
	got := map[string]any{}
	return []any{out, rows, d, v, f, got}
}
