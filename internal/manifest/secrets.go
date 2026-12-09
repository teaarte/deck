package manifest

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"deck2/schemas"
)

// SecretPrefix begins a reference to a secret, $secret.<name>.
const SecretPrefix = schemas.SecretPrefix

// SecretRef finds a reference to a secret; its group is the name.
var SecretRef = regexp.MustCompile(regexp.QuoteMeta(SecretPrefix) + `(` + schemas.SecretChar + `+)`)

// SecretField splits a reference to a field of a secret, <name>.<field>, at its last dot; deck reads it so when no
// secret of the whole name is set.
func SecretField(ref string) (name, field string, ok bool) {
	i := strings.LastIndexByte(ref, '.')
	if i <= 0 || i == len(ref)-1 || !schemas.ValidSecret(ref[:i]) {
		return "", "", false
	}
	return ref[:i], ref[i+1:], true
}

// FieldOf is the field of a secret whose value is a JSON object: a string as it is, another value as its JSON.
func FieldOf(value, field string) (string, error) {
	o, err := DecodeObject([]byte(value))
	if err != nil {
		return "", errors.New("its value is not a JSON object")
	}
	v, ok := o[field]
	if !ok || v == nil {
		return "", fmt.Errorf("its JSON object has no field %q", field)
	}
	if s, ok := v.(string); ok {
		return s, nil
	}
	b, _ := json.Marshal(v)
	return string(b), nil
}

// Secrets are the secrets the tools and MCP servers of a manifest use, sorted; not the tokens login tools get, which
// deck alone keeps.
func (m *Manifest) Secrets() []string {
	all := serverSecrets(m)
	for _, t := range m.Tools.HTTP {
		a := t.AuthOf()
		all = append(all, slices.DeleteFunc(toolSecrets(t), func(n string) bool { return a.Type == "login" && n == a.Kept() })...)
	}
	slices.Sort(all)
	return slices.Compact(all)
}

// Keys are the secrets of Secrets the owner sets: all but the tokens an oauth2 sign-in or a login tool keeps.
func (m *Manifest) Keys() []string {
	var signed []string
	for _, t := range m.Tools.HTTP {
		if k := t.AuthOf().Kept(); k != "" {
			signed = append(signed, k)
		}
	}
	return slices.DeleteFunc(m.Secrets(), func(n string) bool { return slices.Contains(signed, n) })
}

// serverSecrets are the secrets MCP servers of a manifest get in their environment.
func serverSecrets(m *Manifest) []string { return secretRefs(m.Tools.MCP) }

// secretRefs are the names of $secret.<name> in v as JSON.
func secretRefs(v any) []string {
	b, _ := json.Marshal(v)
	var out []string
	for _, s := range SecretRef.FindAllSubmatch(b, -1) {
		out = append(out, string(s[1]))
	}
	return out
}

// toolSecrets are the secrets an HTTP tool sends: $secret.<name> in its request and the names in auth.
func toolSecrets(t HTTPTool) []string {
	out := secretRefs([]any{t.URL, t.Headers, t.Body})
	a := t.AuthOf()
	for _, n := range []string{a.Secret, a.ClientID, a.ClientSecret, a.Kept()} {
		if n != "" {
			out = append(out, n)
		}
	}
	return out
}
