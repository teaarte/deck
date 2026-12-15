package screen

import (
	"fmt"
	"math"

	"deck2/internal/manifest"
	"deck2/internal/protocol"
)

// ChartPoints is the most points a chart draws: the last ones of its source.
const ChartPoints = 500

// chart is the data of a chart: the x of each item and, by series, its value; a value that is not a number is a gap.
func (r *renderer) chart(b manifest.Block, items []map[string]any) (*protocol.Chart, error) {
	if len(items) > ChartPoints {
		items = items[len(items)-ChartPoints:]
	}
	xs := make([]any, 0, len(items))
	for _, it := range items {
		x, err := r.eval(b.X, it)
		if err != nil {
			return nil, fmt.Errorf("x: %w", err)
		}
		xs = append(xs, x)
	}
	series := make([]protocol.Plot, 0, len(b.Series))
	for _, s := range b.Series {
		values := make([]*float64, 0, len(items))
		for _, it := range items {
			y, err := r.eval(s.Y, it)
			if err != nil {
				return nil, fmt.Errorf("series %q: %w", s.Label, err)
			}
			if f, ok := number(y); ok && !math.IsNaN(f) && !math.IsInf(f, 0) {
				values = append(values, &f)
			} else {
				values = append(values, nil)
			}
		}
		series = append(series, protocol.Plot{Label: s.Label, Values: values})
	}
	out := &protocol.Chart{X: xs, Series: series}
	// Details of each point show beside its values when the owner points at it.
	if b.Details != "" {
		details := make([]any, 0, len(items))
		for _, it := range items {
			d, err := r.eval(b.Details, it)
			if err != nil {
				return nil, fmt.Errorf("details: %w", err)
			}
			details = append(details, d)
		}
		out.Details = details
	}
	return out, nil
}

// plotted says a chart has a value other than zero to draw: one of only zeros and gaps is empty.
func plotted(c *protocol.Chart) bool {
	for _, s := range c.Series {
		for _, v := range s.Values {
			if v != nil && *v != 0 {
				return true
			}
		}
	}
	return false
}
