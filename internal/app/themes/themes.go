// Package themes keeps the themes of deck: the shipped ones, the owner's documents over them, and the one in use.
package themes

import (
	"bytes"
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"slices"
	"strconv"
	"strings"

	"deck2/internal/access"
	"deck2/internal/docs"
	"deck2/internal/events"
	"deck2/internal/files"
	"deck2/internal/home"
	"deck2/internal/manifest"
	"deck2/internal/protocol"
	"deck2/internal/registry"
	"deck2/internal/settings"
	"deck2/internal/store"
	"deck2/internal/store/db"
	"deck2/internal/theme"
	"deck2/internal/words"
	"deck2/schemas"
)

type Service struct {
	St    *store.Store
	Home  home.Layout
	Files Files
	// Revised is told a new revision of the theme a workspace wears, after it is saved.
	Revised func(ctx context.Context, workspace int64, theme string, revision int64)
}

// Files keep the pictures of a theme.
type Files interface {
	// Keep stores a file for a project as an upload.
	Keep(ctx context.Context, act registry.Actor, project, name, ctype string, body io.Reader) (int64, error)
	// Thumb stores the light copy of a stored picture with its size and main color.
	Thumb(ctx context.Context, owner registry.Actor, project string, file int64) (sql.NullInt64, files.Light)
	// Drop deletes the uploads a picture did not take.
	Drop(ctx context.Context, ids ...int64)
}

// Format is the schema of a theme.
func Format() json.RawMessage { return schemas.Theme }

func scope(act registry.Actor) docs.Scope { return docs.Scope{Workspace: act.Workspace} }

// revision is the current revision of the owner's document of a theme, 0 for a shipped theme the owner has not changed.
func (s *Service) revision(ctx context.Context, ws int64, name string) int64 {
	d, err := docs.Find(ctx, s.St.Q, docs.Ref{Scope: docs.Scope{Workspace: ws}, Name: theme.DocName(name)})
	if err != nil {
		return 0
	}
	return d.Current
}

// text is the text of a theme: the owner's document, or the shipped one; own says it is a document.
func (s *Service) text(ctx context.Context, q *db.Queries, ws int64, name string) (text []byte, own bool, err error) {
	t, err := docs.CurrentText(ctx, q, docs.Scope{Workspace: ws}, docs.KindTheme, theme.DocName(name))
	if err != nil {
		return nil, false, err
	}
	if t != "" {
		return []byte(t), true, nil
	}
	return theme.Builtin(name), false, nil
}

// Current is the name of the theme a workspace wears; a deleted one gives way to the default.
func (s *Service) Current(ctx context.Context, ws int64) string {
	name := settings.Theme(ctx, s.St.Q, ws)
	if name == "" {
		return theme.Default
	}
	if t, _, err := s.text(ctx, s.St.Q, ws, name); err != nil || t == nil {
		return theme.Default
	}
	return name
}

func (s *Service) look(ctx context.Context, ws int64, name, lang string) (theme.Look, error) {
	raw, _, err := s.text(ctx, s.St.Q, ws, name)
	if err != nil {
		return theme.Look{}, err
	}
	if raw == nil {
		return theme.Look{}, registry.NotFound("no theme %q; deck.themes_list names them", name)
	}
	t, err := theme.Parse(raw)
	if err != nil {
		return theme.Look{}, err
	}
	l := t.Wear(name, lang)
	l.Images = s.images(ctx, ws, name)
	return l, nil
}

// images are the pictures of a theme by slot: the owner's, which the master's project keeps, else those deck ships.
func (s *Service) images(ctx context.Context, ws int64, name string) map[string]any {
	out := map[string]any{}
	pics, err := s.St.Q.ListThemePictures(ctx, db.ListThemePicturesParams{WorkspaceID: ws, Theme: name})
	if err != nil {
		return out
	}
	for _, slot := range theme.Slots {
		if c := files.ThemeImage(pics, slot, name); c != nil {
			out[slot] = c
			continue
		}
		c := files.Cover{Theme: name}
		for _, scheme := range []string{"light", "dark"} {
			file := slot + "-" + scheme + ".webp"
			if theme.Shipped(name, file) == nil {
				continue
			}
			if at := "/api/files/theme/" + name + "/" + file; scheme == "light" {
				c.Light = at
			} else {
				c.Dark = at
			}
		}
		if c.Light != "" || c.Dark != "" {
			c.Light = cmp.Or(c.Light, c.Dark)
			out[slot] = &c
		}
	}
	return out
}

type themeGetIn struct {
	Name string `opt:"" desc:"The theme; the one in use without it"`
	Lang string `opt:"" desc:"Language of the title, such as ru"`
	// Scheme is the scheme a link previews the theme in, which its button Use keeps on the device.
	Scheme string `enum:"light|dark" opt:"" desc:"Previewed scheme"`
}

type lookView struct {
	theme.Look
	Current bool `json:"current"`
	// Revision is the theme's revision a skin is made in: of the owner's document, none (0) for the shipped one.
	Revision int64 `json:"revision,omitempty"`
	// Text is the JSON of the theme to start a change from.
	Text string `json:"text"`
	// Use is the button that puts it on the whole deck, on a theme not in use or previewed in a scheme.
	Use *manifest.Press `json:"use,omitempty"`
}

// useButton puts a theme on the whole deck and, given one, a color scheme on the device.
func useButton(name, scheme string) *manifest.Press {
	in := map[string]any{"name": name}
	if scheme != "" {
		in["scheme"] = scheme
	}
	return manifest.Call("use", registry.Deck("theme_use"), in)
}

func (s *Service) theme(ctx context.Context, act registry.Actor, in themeGetIn) (lookView, error) {
	if err := access.Workspace(act); err != nil {
		return lookView{}, err
	}
	cur := s.Current(ctx, act.Workspace)
	name := in.Name
	if name == "" {
		name = cur
	}
	l, err := s.look(ctx, act.Workspace, name, registry.Lang(ctx))
	if err != nil && in.Name == "" && name != theme.Default {
		name = theme.Default
		l, err = s.look(ctx, act.Workspace, name, registry.Lang(ctx))
	}
	raw, _, _ := s.text(ctx, s.St.Q, act.Workspace, name)
	v := lookView{Look: l, Current: name == cur, Revision: s.revision(ctx, act.Workspace, name), Text: string(raw)}
	if !v.Current || in.Scheme != "" {
		v.Use = useButton(name, in.Scheme)
	}
	return v, err
}

type themeView struct {
	Name    string `json:"name"`
	Title   string `json:"title"`
	Mood    string `json:"mood"`
	Current bool   `json:"current"`
	// Builtin is a theme deck ships; Own is the owner's document, over the shipped one of its name when there is one.
	Builtin  bool     `json:"builtin"`
	Own      bool     `json:"own"`
	Schemes  []string `json:"schemes"`
	Problems []string `json:"problems,omitempty"`
	// Off says the owner turned it off: it is not offered to wear.
	Off bool `json:"off"`
	// Use is the button that puts it on the whole deck, on a theme not turned off.
	Use *manifest.Press `json:"use,omitempty"`
	// Actions are its rename, turn off or on and remove, greyed with why where it cannot. spec: SCR-045
	Actions []*manifest.Press `json:"actions"`
}

type themesListIn struct {
	Lang string `opt:"" desc:"Language of the titles, such as ru"`
}

func (s *Service) list(ctx context.Context, act registry.Actor, in themesListIn) ([]themeView, error) {
	if err := access.Workspace(act); err != nil {
		return nil, err
	}
	ds, err := s.St.Q.ListDocuments(ctx, db.ListDocumentsParams{WorkspaceID: act.Workspace, Kind: docs.KindTheme})
	if err != nil {
		return nil, err
	}
	names := theme.Builtins()
	for _, d := range ds {
		if n := theme.NameOf(d.Name); n != "" && !slices.Contains(names, n) {
			names = append(names, n)
		}
	}
	cur := s.Current(ctx, act.Workspace)
	var out []themeView
	for _, n := range names {
		raw, own, err := s.text(ctx, s.St.Q, act.Workspace, n)
		if err != nil {
			return nil, err
		}
		row := themeView{Name: n, Title: n, Current: n == cur, Builtin: theme.Builtin(n) != nil, Own: own,
			Off: settings.ThemeOff(ctx, s.St.Q, act.Workspace, n)}
		if !row.Off {
			row.Use = useButton(n, "")
		}
		round := 1.0
		if t, err := theme.Parse(raw); err != nil {
			row.Problems = []string{err.Error()}
		} else {
			l := t.Wear(n, registry.Lang(ctx))
			row.Title, row.Mood, row.Schemes, row.Problems = l.Title, l.Mood, l.Schemes, l.Problems
			if t.Roundness != nil {
				round = *t.Roundness
			}
		}
		row.Actions = actions(row, round, words.In(registry.Lang(ctx)))
		out = append(out, row)
	}
	return out, nil
}

// actions are the buttons of a theme's card, Wear first unless off; what the theme in use or a shipped one cannot do
// stands greyed with why; the one in use sets its corners on Look. spec: SCR-045, SCR-028, DSCR-040
func actions(t themeView, round float64, ws map[string]string) []*manifest.Press {
	rename := manifest.Answer("rename", registry.Deck("theme_rename"), "title", map[string]any{"name": t.Name, "title": t.Title})
	off := manifest.Call("turn_off", registry.Deck("theme_switch"), map[string]any{"name": t.Name, "off": true})
	if t.Off {
		off = manifest.Call("turn_on", registry.Deck("theme_switch"), map[string]any{"name": t.Name, "off": false})
	}
	remove := manifest.Call("remove", registry.Deck("theme_delete"), map[string]any{"name": t.Name})
	remove.Confirm = true
	why := ""
	switch {
	case t.Current:
		why = manifest.Tr(ws, "It is the theme in use")
	case t.Builtin:
		why = manifest.Tr(ws, "deck ships this theme")
	}
	// Remove of the owner's copy of a shipped theme brings the shipped one back.
	remove.Greyed = why
	if t.Builtin && t.Own && !t.Current {
		remove.Greyed = ""
	}
	if t.Off {
		return []*manifest.Press{rename, off, remove}
	}
	off.Greyed = why
	wear := manifest.Call("wear", registry.Deck("theme_use"), map[string]any{"name": t.Name})
	wear.Primary = true
	if !t.Current {
		return []*manifest.Press{wear, rename, off, remove}
	}
	wear.Greyed = why
	corners := &manifest.Press{Label: manifest.Tr(ws, "Corners"), Icon: "border-radius", Screen: "settings",
		Params: map[string]any{"tab": "Look", "dialog": "corners", "name": t.Name, "roundness": strconv.FormatFloat(round, 'g', -1, 64)}}
	return []*manifest.Press{wear, rename, off, remove, corners}
}

type themeCheckIn struct {
	Name string `opt:"" desc:"A saved theme to check"`
	Text string `type:"text" opt:"" desc:"A theme's JSON to check, not saved"`
}

type checkOut struct {
	OK       bool     `json:"ok"`
	Problems []string `json:"problems"`
	// Preview are the addresses of deck in the theme, the light and the dark scheme, for a saved theme.
	Preview []string `json:"preview,omitempty"`
}

func preview(name string) []string {
	return []string{"/?theme=" + name + "&scheme=light", "/?theme=" + name + "&scheme=dark"}
}

// check is what a check of today refuses in a theme.
func check(name string, raw []byte) []string {
	t, err := theme.Parse(raw)
	if err != nil {
		return []string{err.Error()}
	}
	return t.Wear(name, "").Problems
}

func (s *Service) check(ctx context.Context, act registry.Actor, in themeCheckIn) (any, error) {
	raw := []byte(in.Text)
	if in.Text == "" {
		if in.Name == "" {
			return nil, registry.Invalid("give a theme name or its text")
		}
		var err error
		if raw, _, err = s.text(ctx, s.St.Q, act.Workspace, in.Name); err != nil {
			return nil, err
		}
		if raw == nil {
			return nil, registry.NotFound("no theme %q", in.Name)
		}
	}
	out := checkOut{Problems: check(in.Name, raw)}
	out.OK = len(out.Problems) == 0
	if in.Text == "" {
		out.Preview = preview(in.Name)
	}
	if out.Problems == nil {
		out.Problems = []string{}
	}
	return out, nil
}

type themeSaveIn struct {
	Name       string   `desc:"Lowercase letters, digits and -; a shipped theme's name puts the owner's over it"`
	Text       string   `type:"text" opt:"" desc:"Its JSON by deck.theme_format_get; none keeps the saved one"`
	Roundness  *float64 `opt:"" min:"0" max:"2" desc:"How round its corners are, 0 square, 1 as they are"`
	IfRevision int64    `json:"if_revision" opt:"" desc:"Only while the current revision is still this one"`
	Reason     string   `opt:"" desc:"Why it changed"`
}

// save keeps a theme a check passes as a new revision; a roundness given goes over its text, the saved one without
// text, so Look's slider is one revision of the theme. spec: SCR-028
func (s *Service) save(ctx context.Context, act registry.Actor, in themeSaveIn) (any, error) {
	if err := theme.CheckName(in.Name); err != nil {
		return nil, registry.Invalid("%v", err)
	}
	if in.Roundness != nil {
		text, err := s.rounded(ctx, act, in)
		if err != nil {
			return nil, err
		}
		in.Text, in.Reason = text, cmp.Or(in.Reason, fmt.Sprintf("roundness %g", *in.Roundness))
	}
	if in.Text == "" {
		return nil, registry.Invalid("give the theme's text or its roundness")
	}
	if ps := check(in.Name, []byte(in.Text)); len(ps) > 0 {
		return nil, registry.Invalid("the theme is not saved: %s", strings.Join(ps, "; "))
	}
	var n int64
	err := s.St.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
		ref := docs.Ref{Scope: scope(act), Name: theme.DocName(in.Name)}
		if in.IfRevision != 0 {
			d, err := docs.Find(ctx, q, ref)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return err
			}
			if d.Current != in.IfRevision {
				return registry.Conflict("the theme is at revision %d now, not %d; read it again", d.Current, in.IfRevision)
			}
		}
		var err error
		_, n, _, err = docs.Save(ctx, q, ref, docs.KindTheme, in.Text, act.Author(), in.Reason)
		return err
	})
	if err != nil {
		return nil, err
	}
	if s.Current(ctx, act.Workspace) == in.Name {
		s.Revised(context.WithoutCancel(ctx), act.Workspace, in.Name, n)
	}
	return map[string]any{"name": in.Name, "revision": n, "preview": preview(in.Name)}, nil
}

// rounded is the theme's text, the given one or else the saved one, with the roundness given.
func (s *Service) rounded(ctx context.Context, act registry.Actor, in themeSaveIn) (string, error) {
	raw := []byte(in.Text)
	if in.Text == "" {
		var err error
		if raw, _, err = s.text(ctx, s.St.Q, act.Workspace, in.Name); err != nil {
			return "", err
		}
		if raw == nil {
			return "", registry.NotFound("no theme %q; deck.themes_list names them", in.Name)
		}
	}
	text, err := manifest.WithMember(raw, "roundness", *in.Roundness)
	if err != nil {
		return "", registry.Invalid("%v", err)
	}
	return string(text), nil
}

type themeNameIn struct {
	Name string `desc:"Theme"`
}

func (s *Service) remove(ctx context.Context, act registry.Actor, in themeNameIn) (any, error) {
	var builtin bool
	err := s.St.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
		d, err := docs.Find(ctx, q, docs.Ref{Scope: scope(act), Name: theme.DocName(in.Name)})
		builtin = theme.Builtin(in.Name) != nil
		switch {
		case errors.Is(err, sql.ErrNoRows) && builtin:
			return registry.Invalid("deck ships the theme %s; it is not deleted", in.Name)
		case errors.Is(err, sql.ErrNoRows):
			return registry.NotFound("no theme %q", in.Name)
		case err != nil:
			return err
		case d.Kind != docs.KindTheme:
			return registry.Invalid("%s is no theme", d.Name)
		}
		if _, err = q.DeleteDocument(ctx, db.DeleteDocumentParams{DeletedAt: store.At(s.St.Now()), ID: d.ID}); err != nil {
			return err
		}
		if !builtin {
			if err := settings.SetThemeOff(ctx, q, act.Workspace, in.Name, false); err != nil {
				return err
			}
		}
		return q.DeleteThemePictures(ctx, db.DeleteThemePicturesParams{WorkspaceID: act.Workspace, Theme: in.Name})
	})
	if err != nil {
		return nil, err
	}
	out := map[string]any{"name": in.Name, "deleted": true}
	if builtin {
		out["note"] = fmt.Sprintf("the shipped %s is back", in.Name)
	}
	return out, nil
}

type themeUseIn struct {
	Name   string `desc:"Theme"`
	Scheme string `enum:"light|dark" opt:"" desc:"Scheme kept on this device"`
}

// use puts a theme on the whole deck: a theme new to it gives the device its accent; a scheme given is the device's.
func (s *Service) use(ctx context.Context, act registry.Actor, in themeUseIn) (any, error) {
	raw, _, err := s.text(ctx, s.St.Q, act.Workspace, in.Name)
	if err != nil {
		return nil, err
	}
	if raw == nil {
		return nil, registry.NotFound("no theme %q; deck.themes_list names them", in.Name)
	}
	t, err := theme.Parse(raw)
	if err != nil {
		return nil, registry.Invalid("%v", err)
	}
	if in.Scheme != "" && act.Device == 0 {
		return nil, registry.Refuse("the color scheme is kept for each device, and this call comes from none")
	}
	if settings.ThemeOff(ctx, s.St.Q, act.Workspace, in.Name) {
		return nil, registry.Conflict("the owner turned the theme %s off; turn it on first", in.Name)
	}
	fresh := in.Name != s.Current(ctx, act.Workspace)
	err = s.St.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
		if act.Device != 0 && fresh && slices.Contains(theme.Palette.Accents, t.Accent) {
			if err := settings.SetLook(ctx, q, act.Workspace, act.Device, "accent", t.Accent); err != nil {
				return err
			}
		}
		if in.Scheme != "" {
			if err := settings.SetLook(ctx, q, act.Workspace, act.Device, "scheme", in.Scheme); err != nil {
				return err
			}
		}
		return settings.SetTheme(ctx, q, act.Workspace, in.Name)
	})
	if err != nil {
		return nil, err
	}
	out := map[string]any{"name": in.Name, "current": true}
	if t.Accent != "" {
		out["accent"] = t.Accent
	}
	return out, nil
}

type themeRenameIn struct {
	Name  string `desc:"Theme"`
	Title string `desc:"The name the owner sees, in every language of the theme"`
}

// rename gives a theme the name the owner sees in a new revision of its text; its name, which deck wears it by,
// stays. spec: SCR-045
func (s *Service) rename(ctx context.Context, act registry.Actor, in themeRenameIn) (any, error) {
	title := strings.TrimSpace(in.Title)
	if title == "" {
		return nil, registry.Invalid("a theme needs a name to show")
	}
	raw, _, err := s.text(ctx, s.St.Q, act.Workspace, in.Name)
	if err != nil {
		return nil, err
	}
	if raw == nil {
		return nil, registry.NotFound("no theme %q; deck.themes_list names them", in.Name)
	}
	var t struct {
		Title map[string]string `json:"title"`
	}
	_ = json.Unmarshal(raw, &t)
	titles := map[string]string{"en": title}
	for lang := range t.Title {
		titles[lang] = title
	}
	text, err := manifest.WithMember(raw, "title", titles)
	if err != nil {
		return nil, registry.Invalid("%v", err)
	}
	return s.save(ctx, act, themeSaveIn{Name: in.Name, Text: string(text), Reason: "renamed to " + title})
}

type themeSwitchIn struct {
	Name string `desc:"Theme"`
	Off  bool   `desc:"Turn it off when true, on again when false"`
}

// switchOff turns a theme off, so Look does not offer it, or on again; the theme in use and the shipped one stay on.
// spec: SCR-045
func (s *Service) switchOff(ctx context.Context, act registry.Actor, in themeSwitchIn) (any, error) {
	if !s.Exists(ctx, act.Workspace, in.Name) {
		return nil, registry.NotFound("no theme %q; deck.themes_list names them", in.Name)
	}
	switch {
	case in.Off && in.Name == s.Current(ctx, act.Workspace):
		return nil, registry.Conflict("the theme %s is in use; wear another first", in.Name)
	case in.Off && theme.Builtin(in.Name) != nil:
		return nil, registry.Conflict("deck ships the theme %s; it stays on", in.Name)
	}
	err := s.St.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
		return settings.SetThemeOff(ctx, q, act.Workspace, in.Name, in.Off)
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{"name": in.Name, "off": in.Off}, nil
}

// Skin is the skin of a module's widget in the worn theme, any revision of it, with that theme's picture layers; nil
// without either. A stored skin that sets the card's shell is worn without those parts, with the warning.
func (s *Service) Skin(ctx context.Context, p db.Project, w *manifest.Widget) (*protocol.Skin, []string) {
	theme := s.Current(ctx, p.WorkspaceID)
	var sk struct {
		Theme string `json:"theme"`
		protocol.Skin
	}
	var warnings []string
	text, err := docs.CurrentText(ctx, s.St.Q, docs.ProjectScope(p), docs.KindDoc, docs.SkinName(w.Name))
	text, shell := docs.SkinShell(text)
	worn := err == nil && text != "" && docs.CheckSkin(text) == nil && json.Unmarshal([]byte(text), &sk) == nil && sk.Theme == theme
	if !worn {
		sk.Skin = protocol.Skin{}
	} else if len(shell) > 0 {
		warnings = []string{docs.ShellWarning(shell)}
	}
	sk.Layers = s.layers(ctx, p, w, theme)
	if !worn && len(sk.Layers) == 0 {
		return nil, nil
	}
	return &sk.Skin, warnings
}

// skinFormat is the schema of a skin whole: the parts of the catalog it refers to are its own $defs.
func skinFormat(context.Context, registry.Actor, struct{}) (json.RawMessage, error) {
	c := schemas.ReadCatalog()
	var sk map[string]json.RawMessage
	if err := json.Unmarshal(bytes.ReplaceAll(schemas.Skin, []byte(`"catalog.json#/`), []byte(`"#/`)), &sk); err != nil {
		return nil, err
	}
	defs := map[string]json.RawMessage{}
	for _, n := range []string{"skin", "skinLook", "amount"} {
		defs[n] = c.Defs[n]
	}
	sk["$defs"], _ = json.Marshal(defs)
	return json.Marshal(sk)
}

// Commands are the commands of themes.
func (s *Service) Commands() []*registry.Command {
	return slices.Concat(s.themeCommands(), s.pictureCommands())
}

func (s *Service) themeCommands() []*registry.Command {
	return []*registry.Command{
		registry.Read("themes_list", "Themes",
			"Lists the themes of deck: the shipped ones and the owner's, which one is in use and what a check refuses in each.",
			registry.Everyone, s.list).Brief("name", "title", "current").On(events.Documents, events.Settings),
		registry.Read("theme_get", "Theme",
			"Returns a theme as worn: CSS, fonts, density, mood, pictures and tokens by scheme (MCP Apps' style variables); the one in use without a name.",
			registry.Everyone, s.theme).On(events.Documents, events.Settings, events.Files),
		registry.Read("theme_format_get", "Theme format",
			"Returns the JSON Schema of a theme with the catalog of its tokens, variables and classes.",
			registry.Everyone, func(context.Context, registry.Actor, struct{}) (json.RawMessage, error) { return Format(), nil }).Brings(registry.FromDeck).On(registry.Static),
		registry.Read("skin_format_get", "Skin format",
			"Returns the JSON Schema of a widget's skin, the module's document skins/<widget>.json.",
			registry.Everyone, skinFormat).Brings(registry.FromDeck).On(registry.Static),
		registry.Def("theme_check", "Check theme",
			"Checks a theme without saving it: its schema, its CSS and the contrast of its text in both schemes with every accent; for a saved theme also the addresses of deck in it, light and dark.",
			registry.OwnerSide, s.check).Brings(registry.FromDeck).Stays(),
		registry.Def("theme_save", "Save theme",
			"Creates or changes a theme; one a check refuses is not saved.",
			registry.OwnerSide, s.save).Brings(registry.FromDeck).Stays(),
		registry.Def("theme_delete", "Delete theme",
			"Deletes the owner's theme; over a shipped one, the shipped one comes back.",
			registry.OwnerSide, s.remove).Brings(registry.FromDeck).Stays(),
		registry.Def("theme_rename", "Rename theme",
			"Gives a theme the name the owner sees, in every language of it, as a new revision; its name stays.",
			registry.OwnerOnly, s.rename).Stays(),
		registry.Def("theme_switch", "Turn theme off or on",
			"Turns a theme off, so it is not offered to wear, or on again; the theme in use and the one deck ships stay on.",
			registry.OwnerOnly, s.switchOff).Stays(),
		registry.Def("theme_use", "Use theme",
			"Puts a theme on the whole deck; a scheme given stays on the calling device.",
			registry.OwnerOnly, s.use).Stays(),
	}
}

// Exists reports whether a theme of the name is there, shipped or the owner's.
func (s *Service) Exists(ctx context.Context, ws int64, name string) bool {
	raw, _, err := s.text(ctx, s.St.Q, ws, name)
	return err == nil && raw != nil
}

// Settle puts the default theme on a workspace whose theme is gone, such as one deck no longer ships, and says so
// once in the feed.
func (s *Service) Settle(ctx context.Context) {
	wss, err := s.St.Q.ListWorkspaces(ctx)
	if err != nil {
		return
	}
	for _, ws := range wss {
		name := settings.Theme(ctx, s.St.Q, ws)
		if name == "" || s.Exists(ctx, ws, name) {
			continue
		}
		m, err := access.Master(ctx, s.St.Q, ws)
		if err != nil {
			continue
		}
		err = s.St.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
			if err := settings.SetTheme(ctx, q, ws, theme.Default); err != nil {
				return err
			}
			return store.AddDeckNote(ctx, q, store.DeckNote{CreatedAt: store.Time(s.St.Now()), ProjectID: m.ID,
				Text: fmt.Sprintf("The theme %s is gone from deck, so deck wears %s now; ask Deki to make %s again from its example.", name, theme.Default, name)})
		})
		if err != nil {
			slog.Error("themes: settle the theme of a workspace", "workspace", ws, "err", err)
		}
	}
}
