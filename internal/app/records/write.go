package records

import (
	"bufio"
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"strings"
	"time"

	"deck2/internal/access"
	"deck2/internal/docs"
	"deck2/internal/manifest"
	"deck2/internal/registry"
	"deck2/internal/store"
	"deck2/internal/store/db"
	"deck2/internal/untrusted"
)

type UpsertResult struct {
	Written int `json:"written"`
	// IDs are the ids of the written records, in order.
	IDs    []int64  `json:"ids"`
	Errors []string `json:"errors,omitempty"`
}

// UpsertJSONL writes one record per line; records with an existing key are updated. A new record keeps the process
// that wrote it, when one did.
func UpsertJSONL(ctx context.Context, q *db.Queries, now time.Time, projectID, process int64, m *manifest.Manifest, collection, jsonl string) (UpsertResult, error) {
	var recs []map[string]any
	var out UpsertResult
	sc := bufio.NewScanner(strings.NewReader(jsonl))
	sc.Buffer(make([]byte, 1<<20), 16<<20)
	for line := 1; sc.Scan(); line++ {
		text := strings.TrimSpace(sc.Text())
		if text == "" {
			continue
		}
		r, err := manifest.DecodeObject([]byte(text))
		if err != nil {
			out.Errors = append(out.Errors, fmt.Sprintf("line %d: %v", line, err))
			continue
		}
		recs = append(recs, r)
	}
	if err := sc.Err(); err != nil {
		return out, registry.Invalid("records: %v", err)
	}
	res, err := upsert(ctx, q, now, projectID, process, m, collection, recs)
	res.Errors = append(out.Errors, res.Errors...)
	return res, err
}

// upsert validates each record against the collection schema and writes it by its key; run it in
// a transaction so the immutable-field check and the write see the same record.
func upsert(ctx context.Context, q *db.Queries, now time.Time, projectID, process int64, m *manifest.Manifest, collection string, recs []map[string]any) (UpsertResult, error) {
	c := m.Collection(collection)
	if c == nil {
		return UpsertResult{}, unknownCollection(m, collection)
	}
	var out UpsertResult
	err := func() error {
		for i, r := range recs {
			key, err := c.RecordKey(r)
			if err != nil {
				out.Errors = append(out.Errors, fmt.Sprintf("records[%d]: %v", i, err))
				continue
			}
			prev, err := q.GetRecordByKey(ctx, db.GetRecordByKeyParams{ProjectID: projectID, Collection: collection, Key: key})
			switch {
			case err == nil:
				old, derr := manifest.DecodeObject([]byte(prev.Data))
				if derr == nil {
					if err := c.CheckImmutable(old, r); err != nil {
						out.Errors = append(out.Errors, fmt.Sprintf("records[%d]: %v", i, err))
						continue
					}
				}
			case !errors.Is(err, sql.ErrNoRows):
				return err
			}
			data := manifest.JSON(r, "")
			rec, err := q.UpsertRecord(ctx, db.UpsertRecordParams{ProjectID: projectID, Collection: collection, Key: key, Data: string(data), Now: store.Time(now),
				ProcessID: store.ID(process)})
			if err != nil {
				return err
			}
			out.Written++
			out.IDs = append(out.IDs, rec.ID)
		}
		return nil
	}()
	if err != nil {
		return UpsertResult{}, err
	}
	return out, nil
}

// Update writes the new data of a record; the key and immutable fields must stay the same.
func Update(ctx context.Context, q *db.Queries, now time.Time, rec db.Record, m *manifest.Manifest, data map[string]any) error {
	c := m.Collection(rec.Collection)
	if c == nil {
		return registry.Invalid("collection %q no longer exists", rec.Collection)
	}
	key, err := c.RecordKey(data)
	if err != nil {
		return registry.Invalid("%v", err)
	}
	if key != rec.Key {
		return registry.Invalid("the change would move the record key from %q to %q; key fields cannot change", rec.Key, key)
	}
	if old, err := manifest.DecodeObject([]byte(rec.Data)); err == nil {
		if err := c.CheckImmutable(old, data); err != nil {
			return registry.Invalid("%v", err)
		}
	}
	b := manifest.JSON(data, "")
	n, err := q.UpdateRecordData(ctx, db.UpdateRecordDataParams{Data: string(b), Now: store.Time(now), ID: rec.ID, ProjectID: rec.ProjectID, Collection: rec.Collection, Key: rec.Key})
	if err != nil {
		return err
	}
	if n == 0 {
		return registry.NotFound("record %d no longer exists", rec.ID)
	}
	return nil
}

// writeRecords runs a record write in one transaction with the manifest it validates against, so a manifest
// save cannot change the schema between the check and the write.
func (s *Service) writeRecords(ctx context.Context, p db.Project, f func(ctx context.Context, q *db.Queries, m *manifest.Manifest) error) error {
	return s.St.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
		m, err := docs.Manifest(ctx, q, p)
		if err != nil {
			return err
		}
		return f(ctx, q, m)
	})
}

type recordUpsertIn struct {
	Project    string `type:"project" opt:"" desc:"Project name; defaults to the caller's own project"`
	Collection string `desc:"Collection name"`
	Records    string `type:"text" desc:"Records as JSONL: one JSON object per line"`
}

func (s *Service) recordUpsert(ctx context.Context, act registry.Actor, in recordUpsertIn) (any, error) {
	p, err := access.Project(ctx, s.St.Q, act, in.Project)
	if err == nil {
		err = access.MayChange(ctx, s.St.Q, act, p)
	}
	if err != nil {
		return nil, err
	}
	var out UpsertResult
	err = s.writeRecords(ctx, p, func(ctx context.Context, q *db.Queries, m *manifest.Manifest) error {
		if err := numbered(ctx, m, in.Collection); err != nil {
			return err
		}
		out, err = UpsertJSONL(ctx, q, s.St.Now(), p.ID, act.ProcessID, m, in.Collection, in.Records)
		return err
	})
	return out, err
}

// maxBatch is the most records one record_update by where changes. spec: DATA-002
const maxBatch = 100

type recordUpdateIn struct {
	Record      int64  `type:"record" opt:"" desc:"Record id"`
	Data        string `type:"json" opt:"" desc:"New record JSON"`
	Patch       string `type:"json" opt:"" desc:"Only these fields change; null removes one"`
	IfUpdatedAt string `json:"if_updated_at" type:"datetime" opt:"" desc:"Refused when a record changed after this time"`
	Project     string `type:"project" opt:"" desc:"Project of where; the caller's own by default"`
	Collection  string `opt:"" desc:"Collection of where"`
	Where       string `type:"json" opt:"" desc:"Instead of record: the records to patch, as in records_list"`
	Max         int    `opt:"" desc:"Refused when where matches more records; 100 by default and at most"`
}

func (s *Service) recordUpdate(ctx context.Context, act registry.Actor, in recordUpdateIn) (any, error) {
	many := strings.TrimSpace(in.Where) != ""
	switch {
	case many && (in.Record != 0 || in.Data != ""):
		return nil, registry.Invalid("where changes records by patch: give where with patch, or record with data or patch")
	case many && in.Patch == "":
		return nil, registry.Invalid("where needs patch: the fields that change in every record it names")
	case many && in.Collection == "":
		return nil, registry.Invalid("where needs collection")
	case !many && in.Record == 0:
		return nil, registry.Invalid("record or where is required")
	case !many && (in.Data == "") == (in.Patch == ""):
		return nil, registry.Invalid("give data, the whole new data, or patch, only the fields that change: one of them")
	case !many && (in.Max != 0 || in.Project != "" || in.Collection != ""):
		return nil, registry.Invalid("project, collection and max go with where; a record names its own")
	case in.Max < 0 || in.Max > maxBatch:
		return nil, registry.Invalid("max is from 1 to %d", maxBatch)
	}
	var since time.Time
	if in.IfUpdatedAt != "" {
		t, err := store.ParseTime(in.IfUpdatedAt)
		if err != nil {
			return nil, registry.Invalid("if_updated_at is not a time: %v", err)
		}
		since = t
	}
	edit, err := editOf(in.Data, in.Patch)
	if err != nil {
		return nil, err
	}
	if many {
		return s.updateWhere(ctx, act, in, since, edit)
	}
	rec, err := s.St.Q.GetRecord(ctx, in.Record)
	rec, p, err := access.Owned(ctx, s.St.Q, act, rec, err, rec.ProjectID, registry.NotFound("no record %d", in.Record))
	if err == nil {
		err = access.MayChange(ctx, s.St.Q, act, p)
	}
	if err != nil {
		return nil, err
	}
	err = s.writeRecords(ctx, p, func(ctx context.Context, q *db.Queries, m *manifest.Manifest) error {
		cur, err := q.GetRecord(ctx, rec.ID)
		if errors.Is(err, sql.ErrNoRows) || err == nil && cur.ProjectID != p.ID {
			return registry.NotFound("record %d no longer exists", rec.ID)
		}
		if err == nil {
			err = numbered(ctx, m, cur.Collection)
		}
		if err != nil {
			return err
		}
		return s.change(ctx, q, m, cur, since, edit)
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{"ok": true, "changed": 1}, nil
}

// updateWhere picks the records where names on a reader, refuses more than max before any write, and in one
// transaction patches only those, each as it was read. spec: DATA-002, DDATA-002
func (s *Service) updateWhere(ctx context.Context, act registry.Actor, in recordUpdateIn, since time.Time, edit func(map[string]any) map[string]any) (any, error) {
	p, err := access.Project(ctx, s.St.Q, act, in.Project)
	if err == nil {
		err = access.MayChange(ctx, s.St.Q, act, p)
	}
	if err != nil {
		return nil, err
	}
	m, err := docs.Manifest(ctx, s.St.Q, p)
	if err != nil {
		return nil, err
	}
	if m.Collection(in.Collection) == nil {
		return nil, unknownCollection(m, in.Collection)
	}
	all, err := s.St.Q.ListRecords(ctx, db.ListRecordsParams{ProjectID: p.ID, Collection: in.Collection})
	if err != nil {
		return nil, err
	}
	found, err := matching(all, in.Where)
	if err != nil {
		return nil, err
	}
	most := cmp.Or(in.Max, maxBatch)
	if len(found) > most {
		return nil, registry.Invalid("where matches %d records, more than max %d: nothing changed; narrow where or raise max (at most %d)", len(found), most, maxBatch)
	}
	if len(found) == 0 {
		return map[string]any{"ok": true, "changed": 0}, nil
	}
	err = s.writeRecords(ctx, p, func(ctx context.Context, q *db.Queries, m *manifest.Manifest) error {
		if err := numbered(ctx, m, in.Collection); err != nil {
			return err
		}
		before := make([]string, 0, len(found))
		for _, seen := range found {
			r, err := q.GetRecord(ctx, seen.ID)
			if errors.Is(err, sql.ErrNoRows) || err == nil && (r.UpdatedAt != seen.UpdatedAt || r.ProjectID != p.ID || r.Collection != in.Collection) {
				return registry.Conflict("record %d changed while where searched: nothing changed; call again", seen.ID)
			}
			if err != nil {
				return err
			}
			if err := s.change(ctx, q, m, r, since, edit); err != nil {
				return err
			}
			before = append(before, r.Data)
		}
		if act.Kind == registry.Owner || p.Status == store.ProjectDraft {
			return nil
		}
		back, _ := json.Marshal(map[string]any{"project": p.Name, "collection": in.Collection, "records": strings.Join(before, "\n")})
		name := registry.Deck("record_update")
		return store.AddChange(ctx, q, db.AddFeedParams{CreatedAt: store.Time(s.St.Now()), WorkspaceID: p.WorkspaceID, ProjectID: p.ID,
			Author: act.Author(), Text: fmt.Sprintf("%s made without you: changed %d records of %s where %s", name, len(found), in.Collection, untrusted.Line(in.Where, 200)),
			Actions: "[]", Command: registry.Deck("record_upsert"), Params: string(back), ProcessID: store.ID(act.ProcessID),
			What: name + " made without you"})
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{"ok": true, "changed": len(found)}, nil
}

// change writes the edit of one record, refused as changed when it changed after since.
func (s *Service) change(ctx context.Context, q *db.Queries, m *manifest.Manifest, rec db.Record, since time.Time, edit func(map[string]any) map[string]any) error {
	if !since.IsZero() {
		if at, err := store.ParseTime(rec.UpdatedAt); err == nil && at.After(since) {
			return registry.Conflict("record %d changed at %s, after if_updated_at %s: read it again", rec.ID, rec.UpdatedAt, store.Time(since))
		}
	}
	old, err := manifest.DecodeObject([]byte(rec.Data))
	if err != nil {
		old = map[string]any{}
	}
	return Update(ctx, q, s.St.Now(), rec, m, edit(old))
}

// editOf is the edit of a record's data: the whole new data, or the old data with the fields of patch set.
func editOf(data, patch string) (func(map[string]any) map[string]any, error) {
	if data != "" {
		whole, err := manifest.DecodeObject([]byte(data))
		if err != nil {
			return nil, registry.Invalid("data is not a JSON object: %v", err)
		}
		return func(map[string]any) map[string]any { return whole }, nil
	}
	fields, err := manifest.DecodeObject([]byte(patch))
	if err != nil {
		return nil, registry.Invalid("patch is not a JSON object: %v", err)
	}
	return func(old map[string]any) map[string]any {
		next := maps.Clone(old)
		for k, v := range fields {
			if v == nil {
				delete(next, k)
			} else {
				next[k] = v
			}
		}
		return next
	}, nil
}

// matching keeps the records where is true for, in records_list's form: an expression or a JSON object of field to value.
func matching(recs []db.Record, where string) ([]db.Record, error) {
	where = strings.TrimSpace(where)
	if strings.HasPrefix(where, "{") {
		var err error
		if where, err = equality(where); err != nil {
			return nil, registry.Invalid("where: %v", err)
		}
	}
	keep, err := manifest.Filter(where)
	if err != nil {
		return nil, registry.Invalid("where: %v", err)
	}
	var out []db.Record
	for _, r := range recs {
		env, err := manifest.DecodeObject([]byte(r.Data))
		if err != nil {
			continue
		}
		env["_id"], env["_updated"] = r.ID, r.UpdatedAt
		ok, err := keep(env)
		if err != nil {
			return nil, registry.Invalid("where: record %d: %v", r.ID, err)
		}
		if ok {
			out = append(out, r)
		}
	}
	return out, nil
}

// numbers says a write of records goes into a collection whose schema holds no free text, by the manifest as it is now.
// spec: GATE-018, DGATE-011
func (s *Service) numbers(ctx context.Context, act registry.Actor, input json.RawMessage) bool {
	var in struct {
		Project    string `json:"project"`
		Collection string `json:"collection"`
		Record     int64  `json:"record"`
	}
	if json.Unmarshal(input, &in) != nil {
		return false
	}
	project := act.ProjectID
	switch {
	case in.Record != 0:
		r, err := s.St.Q.GetRecord(ctx, in.Record)
		if err != nil {
			return false
		}
		project, in.Collection = r.ProjectID, r.Collection
	case in.Project != "":
		p, err := s.St.Q.GetProjectByName(ctx, db.GetProjectByNameParams{WorkspaceID: act.Workspace, Name: in.Project})
		if err != nil {
			return false
		}
		project = p.ID
	}
	if project == 0 {
		return false
	}
	m, _, err := docs.Rights(ctx, s.St.Q, project)
	return err == nil && m != nil && numbersOnly(m, in.Collection)
}

func (s *Service) writeCommands() []*registry.Command {
	return []*registry.Command{
		registry.Def("record_upsert", "Write records",
			"Writes records into a collection; records with an existing key are updated.",
			registry.Everyone, s.recordUpsert).Brings(registry.FromDeck).Stays().Writing(s.numbers).
			Answers(`Answer: {"written", "ids": the ids of the records written, in order, "errors": a line for each record not written}. Example input: {"collection": "notes", "records": "{\"title\": \"A\"}\n{\"title\": \"B\"}"}.`),
		registry.Def("record_update", "Edit record",
			"Changes the data of records; key fields cannot change.",
			registry.Everyone, s.recordUpdate).Brings(registry.FromDeck).Stays().Writing(s.numbers).
			Answers(`Answer: {"ok": true, "changed": n}. patch: only the fields given change, a field written meanwhile stays; or data: the whole new data, key fields as they are. if_updated_at: the updated_at read. where (as in records_list) with collection and patch changes every record it names, none when more than max match. Example input: {"record": 7, "patch": {"status": "done"}}.`),
	}
}
