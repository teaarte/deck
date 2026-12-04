package untrusted

import (
	"cmp"
	"encoding/json"
	"fmt"
	"strings"
)

// The kinds of a first source of text from outside.
const (
	WebFetch  = "web_fetch"
	WebSearch = "web_search"
	Network   = "network"
	Tool      = "tool"
	Token     = "token"
	File      = "file"
)

// The kinds of the data of a module text from outside passes through.
const (
	Data   = "data"
	Memory = "memory"
	Skills = "skills"
)

// From is where the text from outside a process or the data of a module holds came from, as data: its first source and
// the data of a module it last passed through. deck writes it; its subject and project are names, cut.
type From struct {
	Source Source `json:"source"`
	Via    *Via   `json:"via,omitempty"`
}

// Source is the first source: its kind and the host or name it is of.
type Source struct {
	Kind    string `json:"kind"`
	Subject string `json:"subject,omitempty"`
}

// Via is the data of a module the text passed through: data, memory or skills, and the module.
type Via struct {
	Kind    string `json:"kind"`
	Project string `json:"project"`
}

// Of is a first source, its subject cut.
func Of(kind, subject string) From {
	return From{Source: Source{Kind: kind, Subject: Cut(subject, 120)}}
}

// Through is f after it passed through the data of a module.
func (f From) Through(kind, project string) From {
	if f.Source.Kind == "" {
		return f
	}
	f.Via = &Via{Kind: kind, Project: project}
	return f
}

// String is f as it is stored, empty for none.
func (f From) String() string {
	if f.Source.Kind == "" {
		return ""
	}
	b, _ := json.Marshal(f)
	return string(b)
}

// FromOf is the From stored as s; none for a mark written before it.
func FromOf(s string) From {
	var f From
	_ = json.Unmarshal([]byte(s), &f)
	return f
}

// sourceSays are the words of a first source by its kind, %s its host or name.
var sourceSays = map[string]string{Network: "the network (%s)", WebFetch: "a web page (%s)", WebSearch: "a web search",
	Tool: "an outside tool (%s)", Token: "automation token %s", File: "files given with the message"}

// viaSays are the words of the data of a module text from outside passed through, by what of the module it is.
var viaSays = map[string]string{Data: "data of %s", Memory: "memory of %s", Skills: "skills of %s"}

// Says is where the text from outside came from in one line, in the words of tr: the data of the module it last passed
// through and its first source; read cut for a mark written before deck kept it as data. spec: GATE-040
func (f From) Says(tr func(string) string, read string) string {
	if sourceSays[f.Source.Kind] == "" {
		return Cut(tr(read), 120)
	}
	src := tr(sourceSays[f.Source.Kind])
	if strings.Contains(src, "%s") {
		src = fmt.Sprintf(src, cmp.Or(f.Source.Subject, "?"))
	}
	if f.Via == nil || viaSays[f.Via.Kind] == "" {
		return src
	}
	return fmt.Sprintf(tr("%s; source: %s"), fmt.Sprintf(tr(viaSays[f.Via.Kind]), f.Via.Project), src)
}

// Trust is the module whose project_trust takes the mark off what it passed through; empty for text a turn read
// itself, whose mark lasts as long as its session. spec: GATE-040
func (f From) Trust() string {
	if f.Via == nil {
		return ""
	}
	return f.Via.Project
}

// reasons are why a request of a marked call asks, plainly, by the kind of the first source; %s is where it came from.
var reasons = map[string]string{
	Network:   "Waits: the module read the internet (%s), so I ask your yes to this very call",
	WebFetch:  "Waits: the module read the internet (%s), so I ask your yes to this very call",
	WebSearch: "Waits: the module read the internet (%s), so I ask your yes to this very call",
	Tool:      "Waits: the module read an answer from outside (%s), so I ask your yes to this very call",
	Token:     "Waits: the module read words from outside deck (%s), so I ask your yes to this very call",
	File:      "Waits: the module read files from outside deck (%s), so I ask your yes to this very call",
}

// Reason is why a request of a marked call asks, plainly, by the kind of its first source, with %s for where it came
// from; empty for a mark written before deck kept its source. spec: GATE-040
func (f From) Reason() string { return reasons[f.Source.Kind] }
