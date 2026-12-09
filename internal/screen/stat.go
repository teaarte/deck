package screen

import (
	"fmt"
	"math"

	"deck2/internal/manifest"
	"deck2/internal/protocol"
)

// stat is the value of a stat over rows, with its tone, its buttons and, when it compares, the previous value and
// the change from it.
func (r *renderer) stat(b manifest.Block, items []map[string]any, out protocol.Data) (protocol.Data, error) {
	expr := b.Value
	if expr == "" {
		expr = "len(rows)"
	}
	env := map[string]any{"rows": items}
	v, err := r.eval(expr, env)
	if err != nil {
		return nil, fmt.Errorf("value: %w", err)
	}
	if v == nil {
		return empty(out, b), nil
	}
	out.Value(v).Tone(r.tone(b.Tone, env))
	if b.Compare != nil {
		prev, err := r.eval(b.Compare.Previous, env)
		if err != nil {
			return nil, fmt.Errorf("compare previous: %w", err)
		}
		if prev != nil {
			c, ok := change(v, prev)
			out.Compared(prev, c, ok)
		}
	}
	acts, err := r.actions(b.Actions, r.req.Record, r.record)
	if err != nil {
		return nil, err
	}
	if len(acts) > 0 {
		out.Actions(acts)
	}
	return out, nil
}

// change is how much now moved from before, as a fraction of before; none when either is no number or before is 0.
func change(now, before any) (float64, bool) {
	n, ok1 := number(now)
	p, ok2 := number(before)
	if !ok1 || !ok2 || p == 0 {
		return 0, false
	}
	c := (n - p) / math.Abs(p)
	return c, !math.IsNaN(c) && !math.IsInf(c, 0)
}

func statProps(b manifest.Block, comp map[string]any) {
	shown(comp, b.Format, b.Currency)
	if b.Compare != nil && b.Compare.Label != "" {
		comp["period"] = b.Compare.Label
	}
}
