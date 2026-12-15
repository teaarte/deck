package settings

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	"golang.org/x/text/language"
	"golang.org/x/text/language/display"

	"deck2/internal/registry"
	"deck2/internal/store/db"
	"deck2/internal/theme"
	"deck2/internal/words"
)

// lookDef is a part of the look one device keeps: its value is one of options, labelled in the owner's words.
type lookDef struct {
	name, title, of string
	options, labels []string
}

// languageTitle is the title of the language among the parts of the look: the workspace's, not the device's.
const languageTitle = "Language of the interface (for the whole workspace)"

var onOff = []string{"on", "off"}

// onOffNames are the names the owner reads of on and off.
var onOffNames = []string{"On", "Off"}

// lookDefs are the parts of a device's look; spec: SCR-028
var lookDefs = []lookDef{
	{name: "scheme", title: "Color scheme", of: "auto", options: []string{"auto", "light", "dark"}, labels: []string{"As the system", "Light", "Dark"}},
	{name: "accent", title: "Accent", of: "coral", options: theme.Palette.Accents, labels: named(theme.Palette.Accents, accentNames)},
	{name: "density", title: "Density", of: "default", options: []string{"compact", "default", "comfortable"}, labels: []string{"Compact", "Normal", "Comfortable"}},
	{name: "font", title: "Font size", of: "default", options: []string{"small", "default", "large"}, labels: []string{"Small", "Normal", "Large"}},
	{name: "mascot", title: "Mascot {{name}}", of: "on", options: onOff, labels: onOffNames},
	{name: "motion", title: "Animations", of: "on", options: onOff, labels: onOffNames},
}

// accentNames are the names the owner reads of the accents of the palette.
var accentNames = map[string]string{"coral": "Coral", "blue": "Blue", "indigo": "Indigo", "violet": "Violet", "grape": "Grape",
	"pink": "Pink", "red": "Red", "orange": "Orange", "yellow": "Yellow", "lime": "Lime", "green": "Green", "teal": "Teal",
	"cyan": "Cyan", "gray": "Gray"}

// named are the names of values by names, the value itself where it has none.
func named(values []string, names map[string]string) []string {
	out := make([]string, len(values))
	for i, v := range values {
		out[i] = cmp.Or(names[v], v)
	}
	return out
}

// lookKey is where a device keeps a part of its look.
func lookKey(name string, device int64) string { return fmt.Sprintf("look:%s@%d", name, device) }

// LookNames are the parts of a device's look.
func LookNames() []string {
	out := make([]string, len(lookDefs))
	for i, d := range lookDefs {
		out[i] = d.name
	}
	return out
}

// SetLook keeps a part of a device's look; a value none of its options is refused.
func SetLook(ctx context.Context, q *db.Queries, workspace, device int64, name, value string) error {
	i := slices.IndexFunc(lookDefs, func(d lookDef) bool { return d.name == name })
	if i < 0 {
		return registry.Invalid("no part %q of the look; one of %s", name, strings.Join(LookNames(), ", "))
	}
	if !slices.Contains(lookDefs[i].options, value) {
		return registry.Invalid("%s is one of %s", name, strings.Join(lookDefs[i].options, ", "))
	}
	return q.SetSetting(ctx, db.SetSettingParams{WorkspaceID: workspace, Key: lookKey(name, device), Value: value})
}

// Option is a value a part of the look takes, with its label in the owner's words.
type Option struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// LookView is a part of a device's look: its value, deck's default when the device set none, and Own when it did.
type LookView struct {
	Name    string   `json:"name"`
	Title   string   `json:"title"`
	Value   string   `json:"value"`
	Own     bool     `json:"own"`
	Options []Option `json:"options"`
}

// Look is the language of the workspace, then every part of a device's look, titled in lang.
func Look(ctx context.Context, q *db.Queries, workspace, device int64, lang string) []LookView {
	ws := words.In(lang)
	out := make([]LookView, 0, len(lookDefs)+1)
	used := Language(ctx, q, workspace)
	tongue := LookView{Name: "language", Title: cmp.Or(ws[languageTitle], languageTitle), Value: used, Own: used != "auto"}
	for _, o := range defs[slices.IndexFunc(defs, func(d def) bool { return d.name == "language" })].options {
		label := cmp.Or(ws["As the system"], "As the system")
		if o != "auto" {
			// A language is named in the owner's language, as every word of the screen.
			namer := display.Tags(language.Make(cmp.Or(lang, "en")))
			if namer == nil {
				namer = display.English.Tags()
			}
			name := []rune(cmp.Or(namer.Name(language.Make(o)), o))
			label = strings.ToUpper(string(name[:1])) + string(name[1:])
		}
		tongue.Options = append(tongue.Options, Option{Value: o, Label: label})
	}
	out = append(out, tongue)
	for _, d := range lookDefs {
		v := LookView{Name: d.name, Title: cmp.Or(ws[d.title], d.title), Value: d.of}
		if d.name == "mascot" {
			v.Title = strings.ReplaceAll(v.Title, "{{name}}", MascotName(ctx, q, workspace, lang))
		}
		if got, err := q.GetSetting(ctx, db.GetSettingParams{WorkspaceID: workspace, Key: lookKey(d.name, device)}); err == nil && slices.Contains(d.options, got) {
			v.Value, v.Own = got, true
		}
		for i, o := range d.options {
			label := o
			if i < len(d.labels) {
				label = cmp.Or(ws[d.labels[i]], d.labels[i])
			}
			v.Options = append(v.Options, Option{Value: o, Label: label})
		}
		out = append(out, v)
	}
	return out
}
