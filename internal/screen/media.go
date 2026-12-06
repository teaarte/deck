package screen

import (
	"cmp"
	"encoding/json"
	"fmt"
	"strings"

	"deck2/internal/manifest"
	"deck2/internal/protocol"
)

// file is a line of a media block: the file it names, or why there is none.
func (r *renderer) file(b manifest.Block, it map[string]any) protocol.File {
	line := protocol.File{ID: it["_id"]}
	if b.Item.Title != "" {
		if v, err := r.eval(b.Item.Title, it); err == nil && v != nil {
			line.Title = fmt.Sprint(v)
		}
	}
	var ref any
	if b.Item.File != "" {
		v, err := r.eval(b.Item.File, it)
		if err != nil {
			line.Error = "the file of this line: " + err.Error()
			return line
		}
		ref = v
	}
	if b.Item.Meta != "" {
		if v, err := r.eval(b.Item.Meta, it); err == nil && v != nil && v != "" {
			line.Meta = fmt.Sprint(r.phrased(b.Item.Meta, r.word(r.worded(b.Source, b.Item.Meta, b.Filter), v)))
		}
	}
	line.Cover = r.cover(b, it)
	if ref == nil || ref == "" {
		icon, err := r.eval(b.Item.Icon, it)
		if b.Item.Icon == "" || err != nil || icon == nil || icon == "" {
			line.Error = "this line names no file and no icon"
			return line
		}
		line.Icon = fmt.Sprint(icon)
	} else {
		f, err := r.src.File(r.ctx, r.req.Project, ref)
		if err != nil {
			line.Error = err.Error()
			return line
		}
		// The fields of the file fill those of its line of the same names.
		raw, _ := json.Marshal(f)
		if err := json.Unmarshal(raw, &line); err != nil {
			line.Error = err.Error()
			return line
		}
	}
	if len(b.Actions) > 0 {
		id, _ := it["_id"].(int64)
		if acts, err := r.actions(b.Actions, id, it); err == nil {
			line.Actions = acts
		}
	}
	return line
}

// cover is the picture of a card or a folder tile of an item: where its light copy is read, for each scheme, and its
// main color; nil without one.
func (r *renderer) cover(b manifest.Block, it map[string]any) *protocol.Picture {
	if b.Item == nil || b.Item.Cover == "" {
		return nil
	}
	v, err := r.eval(b.Item.Cover, it)
	if err != nil || v == nil || v == "" {
		return nil
	}
	set := func(s string) *string {
		if s == "" {
			return nil
		}
		return &s
	}
	// A cover as deck's reads give it names where the client reads it, so only deck's own screens take one.
	if m, ok := v.(map[string]any); ok && r.deck() {
		light, _ := m["light"].(string)
		if light == "" {
			return nil
		}
		dark, _ := m["dark"].(string)
		color, _ := m["color"].(string)
		darkColor, _ := m["dark_color"].(string)
		return &protocol.Picture{Light: light, Dark: set(dark), Color: set(color), DarkColor: set(darkColor)}
	}
	f, err := r.src.File(r.ctx, r.req.Project, v)
	if err != nil {
		return nil
	}
	light, _ := cmp.Or(f["thumb"], f["url"]).(string)
	color, _ := f["color"].(string)
	return &protocol.Picture{Light: light, Color: set(color)}
}

// crumbs are the steps of the folder of a file manager, its root first, each with the primary button of a folder
// line of that path; none when the block names no path or has no such button.
func (r *renderer) crumbs(b manifest.Block) []protocol.Crumb {
	if b.Path == "" {
		return nil
	}
	v, err := r.eval(b.Path, nil)
	if err != nil {
		return nil
	}
	path, _ := v.(string)
	steps := []string{""}
	var at []string
	for seg := range strings.SplitSeq(strings.Trim(path, "/"), "/") {
		if seg != "" {
			at = append(at, seg)
			steps = append(steps, strings.Join(at, "/"))
		}
	}
	out := make([]protocol.Crumb, 0, len(steps))
	for i, step := range steps {
		label := r.tr(cmp.Or(b.Title, r.req.Screen.Title, "Folder"))
		if i > 0 {
			label = cmp.Or(r.names[step], at[i-1])
		}
		c := protocol.Crumb{Label: label}
		if i < len(steps)-1 {
			acts, err := r.actions(b.Actions, 0, map[string]any{"name": label, "path": step, "dir": true})
			if err != nil {
				return nil
			}
			for _, a := range acts {
				if a.Primary {
					c.Action = a
					break
				}
			}
			if c.Action == nil {
				return nil
			}
		}
		out = append(out, c)
	}
	return out
}
