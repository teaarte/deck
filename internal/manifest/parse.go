package manifest

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/robfig/cron/v3"
	"github.com/santhosh-tekuri/jsonschema/v6"
	"golang.org/x/text/language"
	"golang.org/x/text/message"

	"deck2/schemas"
)

var CronParser = cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow | cron.Descriptor)

var formatSchema, screenSchema = compile(full)

// moduleSchema is full without what only deck's own screens use.
var moduleSchema, _ = compile(Taught)

func compile(format []byte) (*jsonschema.Schema, *jsonschema.Schema) {
	const url = "mem://deck-manifest.json"
	whole, err := schemas.Compile(format, url)
	if err != nil {
		panic(err)
	}
	screen, err := schemas.Compile(format, url+"#/$defs/screen")
	if err != nil {
		panic(err)
	}
	return whole, screen
}

// Parse checks the format, the manifest schema, then references, expressions and schemas; d is what deck declares
// that sources and buttons are checked against, and nil leaves those to a save.
func Parse(raw []byte, d *Deck) (*Manifest, error) {
	if err := checkVersion(raw); err != nil {
		return nil, err
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("manifest: %w", err)
	}
	var m Manifest
	if err := formatSchema.Validate(doc); err != nil {
		return nil, fmt.Errorf("manifest does not match the format: %w", err)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&m); err != nil {
		return nil, fmt.Errorf("manifest: %w", err)
	}
	m.defaults()
	if err := m.compile(d); err != nil {
		return nil, err
	}
	if err := moduleSchema.Validate(doc); err != nil {
		for _, at := range leaves(err) {
			m.warnings = append(m.warnings, fmt.Sprintf("manifest %s: only on deck's own screens; take it out", at))
		}
	}
	for _, at := range dekiIcons(doc, "") {
		m.warnings = append(m.warnings, fmt.Sprintf("manifest %s: the icon deki is Deki's face, only on deck's own screens; take it out", at))
	}
	m.text = raw
	return &m, nil
}

// defaults fills what a manifest leaves out and writes its hosts one way, before any check reads it: a command runs
// one at a time, a host of a network lower case with "*.x" as x, which already takes the subdomains of x.
func (m *Manifest) defaults() {
	for i := range m.Commands {
		m.Commands[i].Runs = cmp.Or(m.Commands[i].Runs, RunsOne)
	}
	for i, d := range m.Rights {
		if d.Right != Network {
			continue
		}
		out := make([]string, 0, len(d.What))
		for _, h := range d.What {
			out = append(out, strings.TrimPrefix(strings.ToLower(strings.TrimSpace(h)), "*."))
		}
		m.Rights[i].What = out
	}
}

// Warnings are the problems a stored manifest is read with; a save refuses them.
func (m *Manifest) Warnings() []string { return m.warnings }

// Text is the manifest as it was parsed.
func (m *Manifest) Text() []byte { return m.text }

// leaves are the places in a document where a validation failed, without the places that hold them.
func leaves(err error) []string {
	var ve *jsonschema.ValidationError
	if !errors.As(err, &ve) {
		return []string{err.Error()}
	}
	var out []string
	var walk func(e *jsonschema.ValidationError)
	walk = func(e *jsonschema.ValidationError) {
		if len(e.Causes) == 0 {
			if at := "/" + strings.Join(e.InstanceLocation, "/") + " (" + e.ErrorKind.LocalizedString(message.NewPrinter(language.English)) + ")"; !slices.Contains(out, at) {
				out = append(out, at)
			}
			return
		}
		for _, c := range e.Causes {
			walk(c)
		}
	}
	walk(ve)
	return out
}

// dekiIcons are the places of a document whose icon names deki, as a name or a quoted word of an expression.
func dekiIcons(v any, at string) []string {
	var out []string
	switch v := v.(type) {
	case map[string]any:
		for k, x := range v {
			if s, ok := x.(string); ok && k == "icon" && (s == "deki" || strings.Contains(s, "'deki'") || strings.Contains(s, `"deki"`)) {
				out = append(out, at+"/icon")
			}
			out = append(out, dekiIcons(x, at+"/"+k)...)
		}
	case []any:
		for i, x := range v {
			out = append(out, dekiIcons(x, fmt.Sprintf("%s/%d", at, i))...)
		}
	}
	slices.Sort(out)
	return out
}
