package manifest

import (
	"bytes"
	"encoding/json"
	"slices"
)

// button is the label of a built-in button and the Tabler icon it wears without a label of its own.
type button struct{ Label, Icon string }

// verbs are the built-in buttons of deck's screens and data: a button names one instead of a label.
var verbs = map[string]button{
	"close": {"Close", "x"}, "edit": {"Edit", "pencil"}, "replace": {"Replace", "replace"}, "models": {"Models", "cpu"},
	"model": {"Change the model", "switch-horizontal"}, "fallbacks": {"Fallbacks", "list-numbers"}, "try": {"Try", "flask"}, "set": {"Set", "key"},
	"answer": {"Answer", "message"}, "allow": {"Allow", "check"}, "allow_always": {"Always allow here", "checks"}, "allow_work": {"For this work", "player-play"},
	"deny": {"Deny", "x"}, "deny_kept": {"No, and do not ask again", "ban"}, "deny_because": {"Deny because…", "message-x"}, "retry": {"Retry", "refresh"},
	"mark_done": {"Count as done", "check"}, "mark_read": {"Got it", "check"}, "read_all": {"Read all", "checks"},
	"mark": {"Mark", "bookmark"}, "new_session": {"New session", "message-plus"}, "continue": {"Continue", "player-play"},
	"sign_in": {"Sign in", "login"}, "signed_in": {"Signed in", "check"}, "undo": {"Undo", "arrow-back-up"},
	"stop": {"Stop", "player-stop"}, "check": {"Check", "stethoscope"}, "open": {"Open", "arrow-up-right"},
	"run_now": {"Run now", "player-play"}, "run_again": {"Run again", "player-play"}, "pause": {"Pause", "player-pause"}, "restore": {"Bring back", "arrow-back-up"},
	"resume": {"Resume", "player-play"}, "turn_off": {"Turn off", "power"}, "turn_on": {"Enable", "power"},
	"send": {"Send", "send"}, "rework": {"Send back for rework", "repeat"}, "enable": {"Enable module", "player-play"},
	"review": {"Review and enable", "eye-check"}, "export": {"Export", "file-export"}, "revoke": {"Revoke", "ban"},
	"remove": {"Remove", "trash"}, "delete": {"Delete", "trash"}, "download": {"Download", "download"},
	"cancel": {"Cancel", "x"}, "archive": {"Archive", "archive"}, "tell": {"Tell it", "message"},
	"reset_push": {"Reset the push key", "bell-x"}, "settings": {"Settings", "settings"}, "unarchive": {"Bring back", "archive-off"},
	"revert": {"Back to this", "history"}, "save": {"Save", "device-floppy"}, "use": {"Use", "check"}, "wear": {"Wear", "palette"},
	"trust": {"I checked it: trust", "shield-check"}, "distrust": {"Do not trust", "shield-x"},
	"report": {"Report", "report-analytics"}, "rights": {"Rights", "shield-check"},
	"later": {"Later", "clock"}, "add_today": {"Add for today", "plus"},
	"allow_all": {"Allow all", "checks"}, "auto_off": {"Turn off", "bolt-off"}, "rename": {"Rename", "pencil"},
	"add": {"Add", "plus"},
}

// tones are how a verb's button stands; danger for a press that takes something away.
var tones = map[string]string{"delete": "danger", "remove": "danger", "revoke": "danger"}

// roles say what the client does with a verb's button: opens a row's opener, always the yes for good, resumes, aside,
// follows, all and manual as the catalog says.
var roles = map[string]string{"open": "opens", "allow_always": "always", "rework": "resumes", "later": "aside", "run_again": "follows",
	"allow_all": "all", "auto_off": "manual"}

// entityRoles are the roles a verb's button has on an entity's card alone, where they head its "…". spec: SCR-045
var entityRoles = map[string]string{"rename": "rename", "turn_off": "off", "turn_on": "off", "remove": "remove", "delete": "remove",
	"revoke": "remove"}

// entityOrder is the order of the roles in the "…" of an entity's card.
var entityOrder = []string{"rename", "off", "remove"}

// EntityRole is the role of a verb's button on an entity's card; empty for a verb with none.
func EntityRole(verb string) string { return entityRoles[verb] }

// EntityPlace is where a button of a verb stands on an entity's card: 0 the main button, a primary, then 1 to 3 by
// entityOrder, then 4 for the rest.
func EntityPlace(verb string, primary bool) int {
	if primary {
		return 0
	}
	if i := slices.Index(entityOrder, entityRoles[verb]); i >= 0 {
		return i + 1
	}
	return len(entityOrder) + 1
}

// Verb is the label of a built-in button in ws and its icon; empty for a name that is no verb.
func Verb(ws map[string]string, name string) (label, icon string) {
	vb, ok := verbs[name]
	if !ok {
		return "", ""
	}
	return Tr(ws, vb.Label), vb.Icon
}

// IsVerb says deck has a built-in button of this name.
func IsVerb(name string) bool { _, ok := verbs[name]; return ok }

// Labeled is a JSON value with every button that names a verb given its label in ws, its tone and role, and, without
// a label of its own, its icon; the keys keep their order, and a value with no verb comes back as it is.
func Labeled(raw []byte, ws map[string]string) []byte {
	if !bytes.Contains(raw, []byte(`"verb":`)) {
		return raw
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	out, err := labeled(d, ws)
	if err != nil {
		return raw
	}
	return out
}

// labeled copies the next value of d, giving each button of a verb its label, icon, tone and role.
func labeled(d *json.Decoder, ws map[string]string) ([]byte, error) {
	t, err := d.Token()
	if err != nil {
		return nil, err
	}
	switch t {
	case json.Delim('['):
		out := []byte{'['}
		for d.More() {
			v, err := labeled(d, ws)
			if err != nil {
				return nil, err
			}
			if len(out) > 1 {
				out = append(out, ',')
			}
			out = append(out, v...)
		}
		_, err = d.Token()
		return append(out, ']'), err
	case json.Delim('{'):
		out := []byte{'{'}
		var name string
		own, icon, tone, role := false, false, false, false
		for d.More() {
			k, err := d.Token()
			if err != nil {
				return nil, err
			}
			v, err := labeled(d, ws)
			if err != nil {
				return nil, err
			}
			key, _ := k.(string)
			switch key {
			case "verb":
				_ = json.Unmarshal(v, &name)
			case "label":
				// An empty label is none: the verb gives it.
				if own = string(v) != `""`; !own {
					continue
				}
			case "icon":
				icon = true
			case "tone":
				tone = true
			case "role":
				role = true
			}
			if len(out) > 1 {
				out = append(out, ',')
			}
			out = append(append(append(out, JSON(key, "")...), ':'), v...)
		}
		if _, err := d.Token(); err != nil {
			return nil, err
		}
		for _, f := range []struct {
			key, val string
			has      bool
		}{{"tone", tones[name], tone}, {"role", roles[name], role}} {
			if f.val != "" && !f.has {
				if len(out) > 1 {
					out = append(out, ',')
				}
				out = append(append(out, `"`+f.key+`":`...), JSON(f.val, "")...)
			}
		}
		if vb, ok := verbs[name]; ok && !own {
			if len(out) > 1 {
				out = append(out, ',')
			}
			out = append(append(out, `"label":`...), JSON(Tr(ws, vb.Label), "")...)
			if !icon && vb.Icon != "" {
				out = append(append(out, `,"icon":`...), JSON(vb.Icon, "")...)
			}
		}
		return append(out, '}'), nil
	}
	return JSON(t, ""), nil
}
