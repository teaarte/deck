package docs

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"net/netip"
	"strings"
	"sync"
	"time"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"deck2/internal/manifest"
	"deck2/internal/registry"
	"deck2/internal/settings"
	"deck2/internal/store"
	"deck2/internal/store/db"
	"deck2/internal/words"
	"deck2/master"
	"deck2/schemas"
)

// Titles give a project's module by its id as the owner reads it in the language of ctx: its title, else its name,
// Deki for deck's own; "" for no such project, each read once. spec: SCR-034
func Titles(ctx context.Context, q *db.Queries, workspace int64) func(id int64) string {
	titled := Titled(ctx, q, workspace)
	return func(id int64) string { return titled(id, "") }
}

// Titled is Titles by a project's id, or by its name without one; deck's own is known by its name with no read, and a
// project not found reads as the name given.
func Titled(ctx context.Context, q *db.Queries, workspace int64) func(id int64, name string) string {
	lang := registry.Lang(ctx)
	ws, named := words.In(lang), settings.Named(ctx, q, workspace)
	byID, byName := map[int64]string{}, map[string]string{}
	return func(id int64, name string) string {
		if name == master.Name {
			return named(ws, manifest.Tr(ws, "Deki"))
		}
		if t, ok := byID[id]; ok && id != 0 {
			return t
		}
		if t, ok := byName[name]; ok && id == 0 {
			return t
		}
		var p db.Project
		var err error
		if id != 0 {
			p, err = q.GetProject(ctx, id)
		} else {
			p, err = q.GetProjectByName(ctx, db.GetProjectByNameParams{WorkspaceID: workspace, Name: name})
		}
		t := p.Name
		switch {
		case err != nil:
			t = name
		case p.Builtin == 1:
			t = named(ws, manifest.Tr(ws, "Deki"))
		default:
			if m, _ := Manifest(ctx, q, p); m != nil {
				t, _, _ = manifest.Nav(p.Name, m, manifest.Words(ws, m, lang))
			}
		}
		if id != 0 {
			byID[id] = t
		} else {
			byName[name] = t
		}
		return t
	}
}

// Manifest parses the current manifest of a project.
func Manifest(ctx context.Context, q *db.Queries, p db.Project) (*manifest.Manifest, error) {
	s := ProjectScope(p)
	row, err := q.CurrentText(ctx, db.CurrentTextParams{WorkspaceID: s.Workspace, ProjectID: store.ID(s.Project), Name: ManifestName, Kind: KindManifest})
	if errors.Is(err, sql.ErrNoRows) {
		return manifest.Parse(nil, nil)
	}
	if err != nil {
		return nil, err
	}
	return parse(row.ID, row.N, row.Text)
}

// ManifestAt is a stored revision of the manifest of a project; revision 0 is the current one.
func ManifestAt(ctx context.Context, q *db.Queries, projectID, revision int64) (*manifest.Manifest, error) {
	p, err := q.GetProject(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if revision == 0 {
		return Manifest(ctx, q, p)
	}
	d, err := Find(ctx, q, Ref{Scope: ProjectScope(p), Name: ManifestName})
	if err != nil {
		return nil, err
	}
	r, err := Revision(ctx, q, d, revision)
	if err != nil {
		return nil, err
	}
	return parse(d.ID, r.N, r.Text)
}

// parsed keeps manifests by document, revision and text, so a read does not parse and check the JSON again;
// a kept manifest is shared and only read.
var parsed = struct {
	sync.Mutex
	m map[parsedKey]*manifest.Manifest
}{m: map[parsedKey]*manifest.Manifest{}}

type parsedKey struct {
	doc, revision int64
	text          [sha256.Size]byte
}

func parse(doc, revision int64, text string) (*manifest.Manifest, error) {
	key := parsedKey{doc, revision, sha256.Sum256([]byte(text))}
	parsed.Lock()
	m := parsed.m[key]
	parsed.Unlock()
	if m != nil {
		return m, nil
	}
	m, err := manifest.Parse([]byte(text), nil)
	if err != nil {
		return nil, err
	}
	m.Revision = revision
	parsed.Lock()
	if len(parsed.m) >= 512 {
		clear(parsed.m)
	}
	parsed.m[key] = m
	parsed.Unlock()
	return m, nil
}

// Grants are the owner's answers to the rights of a project.
func Grants(ctx context.Context, q *db.Queries, projectID int64) (manifest.Grants, error) {
	rows, err := q.ListGrants(ctx, projectID)
	if err != nil {
		return nil, err
	}
	out := make(manifest.Grants, 0, len(rows))
	for _, r := range rows {
		out = append(out, manifest.Grant{Right: r.Name, Who: r.Who, Subject: r.Subject, Answer: r.Answer, Print: r.Print, Local: addrsOf(r.Addrs), Marked: r.Marked != 0})
	}
	return out, nil
}

// Rights are the current manifest of a project, what it declares, and the owner's answers to it.
func Rights(ctx context.Context, q *db.Queries, projectID int64) (*manifest.Manifest, manifest.Grants, error) {
	p, err := q.GetProject(ctx, projectID)
	if err != nil {
		return nil, nil, err
	}
	m, err := Manifest(ctx, q, p)
	if err != nil {
		return nil, nil, err
	}
	g, err := Grants(ctx, q, projectID)
	return m, g, err
}

// Grant keeps the owner's answer to a right of a project on one subject, from the device of act; local are the addresses
// of the local network the owner saw a network name lead to; none keeps those of an always before.
func Grant(ctx context.Context, q *db.Queries, act registry.Actor, projectID int64, n registry.Need, answer string, local []netip.Addr, now time.Time) error {
	addrs := make([]string, len(local))
	for i, a := range local {
		addrs[i] = a.String()
	}
	return q.SetGrant(ctx, db.SetGrantParams{ProjectID: projectID, Name: n.Right, Who: manifest.WhomOf(n.Right, n.Who), Subject: n.Subject,
		Answer: answer, Print: n.Print, DeviceID: store.ID(act.Device), CreatedAt: store.Time(now), Addrs: strings.Join(addrs, ",")})
}

// addrsOf are the addresses a grant row keeps, comma-separated.
func addrsOf(s string) []netip.Addr {
	var out []netip.Addr
	for _, f := range strings.Split(s, ",") {
		if a, err := netip.ParseAddr(f); err == nil {
			out = append(out, a)
		}
	}
	return out
}

// All are the current manifests of projects by project id, and the error of each that does not load.
func All(ctx context.Context, q *db.Queries, ps []db.Project) (map[int64]*manifest.Manifest, map[int64]error) {
	out, failed := map[int64]*manifest.Manifest{}, map[int64]error{}
	for _, p := range ps {
		m, err := Manifest(ctx, q, p)
		if err != nil {
			failed[p.ID] = err
			continue
		}
		out[p.ID] = m
	}
	return out, failed
}

// SkinsDir holds the skins of a module's widgets, skins/<widget>.json.
const SkinsDir = "skins/"

// SkinName is the document of the skin of a widget of a module.
func SkinName(widget string) string { return SkinsDir + widget + ".json" }

var skinSchema = sync.OnceValues(func() (*jsonschema.Schema, error) {
	return schemas.CompileWith(schemas.Skin, "mem://deck/skin.json", map[string][]byte{"mem://deck/catalog.json": schemas.Catalog})
})

// shellParts are the parts of a look that would set the card's shell: its fill, border, blur, float and reflection.
var shellParts = []string{"fill", "border", "blur", "float", "reflection"}

// ShellWarning is deck's phrase for a skin that sets the card's shell or states, naming the parts.
func ShellWarning(parts []string) string {
	return "the card's shell is the theme's alone and a widget has no states, a skin sets neither: take out " + strings.Join(parts, ", ")
}

// SkinShell is a skin with the parts that set the card's shell taken out (layers and states too), and those parts by
// path.
func SkinShell(text string) (string, []string) {
	var sk map[string]any
	if json.Unmarshal([]byte(text), &sk) != nil || sk == nil {
		return text, nil
	}
	var parts []string
	cut := func(look any, at string) {
		l, _ := look.(map[string]any)
		for _, k := range shellParts {
			if _, ok := l[k]; ok {
				delete(l, k)
				parts = append(parts, at+k)
			}
		}
	}
	cut(sk["look"], "look.")
	for _, k := range []string{"states", "layers"} {
		if _, ok := sk[k]; ok {
			delete(sk, k)
			parts = append(parts, k)
		}
	}
	if len(parts) == 0 {
		return text, nil
	}
	clean, err := json.Marshal(sk)
	if err != nil {
		return text, parts
	}
	return string(clean), parts
}

// CheckSkin refuses a skin its schema does not take, or one that sets the card's shell, with the reason.
func CheckSkin(text string) error {
	if _, parts := SkinShell(text); len(parts) > 0 {
		return registry.Invalid("%s", ShellWarning(parts))
	}
	sch, err := skinSchema()
	if err != nil {
		return err
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader([]byte(text)))
	if err != nil {
		return registry.Invalid("the skin is not JSON: %v", err)
	}
	if err := sch.Validate(doc); err != nil {
		return registry.Invalid("the skin does not match its schema (deck.skin_format_get): %v", err)
	}
	return nil
}

// checkSkinDoc refuses a document of a module under skins/ that is not a skin by its schema, or named otherwise.
func checkSkinDoc(ref Ref, kind, text string) error {
	rest, ok := strings.CutPrefix(ref.Name, SkinsDir)
	if !ok || ref.Project == 0 || ref.OwnerKind != "" {
		return nil
	}
	widget, ok := strings.CutSuffix(rest, ".json")
	if !ok || widget == "" || strings.Contains(widget, "/") || kind != KindDoc {
		return registry.Invalid("skins are documents of kind doc named skins/<widget>.json")
	}
	return CheckSkin(text)
}
