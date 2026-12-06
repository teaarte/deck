package screen

import (
	"fmt"
	"net/http"

	"deck2/internal/docs"
	"deck2/internal/fault"
	"deck2/internal/manifest"
	"deck2/internal/protocol"
	"deck2/internal/registry"
)

// document is what a document block shows, read as the viewer: the document id, or the one named, of the record
// when record is set, with its revisions; a document not written yet comes back empty.
func (r *renderer) document(record, id int64, name string) (*protocol.Doc, error) {
	p := r.req.Project
	var got any
	var err error
	switch {
	case id != 0:
		got, err = r.src.Read(r.ctx, documentRead, map[string]any{"document": id, "history": true}, r.scope)
	case record != 0:
		got, err = r.src.Read(r.ctx, documentRead, map[string]any{"project": p.Name, "name": name, "history": true, "record": record}, r.scope)
	default:
		got, err = r.src.Read(r.ctx, documentRead, map[string]any{"project": p.Name, "name": name, "history": true}, r.scope)
	}
	d, _ := got.(map[string]any)
	switch {
	case id == 0 && fault.Status(err) == http.StatusNotFound:
		text := ""
		v := &protocol.Doc{ID: 0, Project: p.Name, Name: name, Kind: docs.KindDoc, Text: &text, Revision: 0,
			Editable: docs.Editable(docs.KindDoc, name), Revisions: []protocol.Revision{}}
		if record != 0 {
			v.Record = record
		}
		return withSave(v), nil
	case err != nil:
		return nil, err
	case d == nil || d["project"] != p.Name:
		return nil, fmt.Errorf("no document %d in %s", id, p.Name)
	}
	all, _ := d["revisions"].([]any)
	revs := make([]protocol.Revision, 0, len(all))
	editable, _ := d["editable"].(bool)
	for _, rv := range all {
		if m, ok := rv.(map[string]any); ok {
			rev := protocol.Revision{Revision: m["revision"], Author: m["author"], Reason: m["reason"], CreatedAt: m["created_at"]}
			if editable && fmt.Sprint(m["revision"]) != fmt.Sprint(d["revision"]) {
				rev.Revert = manifest.Call("revert", registry.Deck("document_revert"),
					map[string]any{"document": d["id"], "revision": m["revision"], "if_revision": d["revision"]})
			}
			revs = append(revs, rev)
		}
	}
	text, _ := d["text"].(string)
	v := &protocol.Doc{ID: d["id"], Project: p.Name, Name: d["name"], Kind: d["kind"], Text: &text, Revision: d["revision"],
		Editable: editable, Revisions: revs}
	if owner, _ := d["owner_kind"].(string); owner == docs.OwnerRecord {
		v.Record = d["owner_id"]
	}
	return withSave(v), nil
}

// briefed leaves the body of a document or a custom block out of a read by anyone but the owner: its size stays,
// and whole names the block a read of which alone gives it whole.
func (r *renderer) briefed(id string, out protocol.Data) protocol.Data {
	if !r.req.Brief || out == nil {
		return out
	}
	whole := &protocol.Whole{Command: registry.Deck("screen_get"), Block: id}
	switch v := out["value"].(type) {
	case *protocol.Doc:
		n := len(*v.Text)
		v.Text, v.Size, v.Whole = nil, &n, whole
	case *protocol.Custom:
		n := len(v.HTML)
		v.HTML, v.Size, v.Whole = "", &n, whole
	}
	return out
}

// withSave gives an editable document the button that saves its text as a new revision; the owner fills in the
// text, the reason and the revision the edit began from.
func withSave(v *protocol.Doc) *protocol.Doc {
	if !v.Editable {
		return v
	}
	v.Save = manifest.Call("save", registry.Deck("document_save"), map[string]any{"project": v.Project, "name": v.Name, "kind": v.Kind})
	if v.Record != nil {
		v.Save.Params["record"] = v.Record
	}
	return v
}
