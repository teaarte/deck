package manifest

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

var placeholder = regexp.MustCompile(`\{([A-Za-z0-9_]+)\}`)

// secretURL is a URL taken whole from a secret, with a query of input fields after it.
var secretURL = regexp.MustCompile(`^` + SecretRef.String() + `(?:\?(.*))?$`)

// hostName is a host name of hosts: lower case, no scheme, port or wildcard.
var hostName = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+$`)

// SecretURL is the secret an HTTP tool takes its whole URL from and the query of input fields it adds; false when
// its URL is written out.
func SecretURL(t HTTPTool) (name, query string, ok bool) {
	m := secretURL.FindStringSubmatch(t.URL)
	if m == nil {
		return "", "", false
	}
	return m[1], m[2], true
}

// checkTemplate keeps an HTTP tool on its host: input fields fill the path, query, headers and body, never the host,
// and $secret.<name> stands only in headers, string values of a JSON body, or as the whole URL with its hosts.
func checkTemplate(t HTTPTool) []error {
	var errs []error
	fail := func(format string, a ...any) { errs = append(errs, fmt.Errorf(format, a...)) }
	if _, query, ok := SecretURL(t); ok {
		if len(t.Hosts) == 0 {
			fail("a url from a secret needs hosts, the names of the hosts it may point to")
		}
		for _, h := range t.Hosts {
			if !hostName.MatchString(h) {
				fail("hosts: %q is not a host name", h)
			}
		}
		if strings.ContainsAny(query, "#$") {
			fail("url: the query after a secret takes only text and {field}")
		}
		t.URL = "https://host.invalid/?" + query
	} else if len(t.Hosts) > 0 {
		fail("hosts go only with a url from a secret, \"$secret.<name>\"")
	}
	i := strings.Index(t.URL, "://")
	rest := ""
	if i > 0 {
		rest = t.URL[i+3:]
	}
	host, _, _ := strings.Cut(rest, "/")
	host, _, _ = strings.Cut(host, "?")
	u, err := url.Parse(placeholder.ReplaceAllString(t.URL, "x"))
	switch {
	case err != nil || (u.Scheme != "http" && u.Scheme != "https") || host == "":
		fail("url must be an absolute http or https URL")
	case strings.ContainsAny(host, "{}@"):
		fail("url: input fields cannot fill the host")
	}
	if SecretRef.MatchString(t.URL) {
		fail("$secret is allowed only in headers, the string values of a JSON body, or as the whole url")
	}
	if secretOutsideValues(t.Body) {
		fail("$secret goes into a body only as a string value of a JSON body, never into a file or multipart body or a key")
	}
	fields := ObjectOf(t.Input).Fields()
	if fields == nil {
		fields = []string{}
	}
	used := placeholder.FindAllStringSubmatch(t.URL+string(t.Body), -1)
	for _, v := range t.Headers {
		used = append(used, placeholder.FindAllStringSubmatch(v, -1)...)
	}
	for _, m := range used {
		if !slices.Contains(fields, m[1]) {
			fail("{%s} is not an input field", m[1])
		}
	}
	auth := t.AuthOf()
	for _, raw := range []string{auth.AuthURL, auth.TokenURL} {
		if u, err := url.Parse(raw); raw != "" && (err != nil || u.Scheme != "https" && !(u.Scheme == "http" && loopback(u.Hostname()))) {
			fail("oauth2 addresses must be https: %q", raw)
		}
	}
	var kinds map[string]json.RawMessage
	if json.Unmarshal(t.Body, &kinds) == nil && kinds["file"] != nil {
		var file string
		if err := json.Unmarshal(kinds["file"], &file); err != nil || len(kinds) > 1 {
			fail("a file body is {\"file\": \"{field}\"}")
		} else if m := placeholder.FindStringSubmatch(file); m == nil || m[0] != file || !slices.Contains(FieldsOf(t.Input, "file"), m[1]) {
			fail("a file body takes exactly one input field of format file")
		}
	}
	if json.Unmarshal(t.Body, &kinds) == nil && kinds["multipart"] != nil {
		var parts map[string]string
		if len(kinds) > 1 || json.Unmarshal(kinds["multipart"], &parts) != nil {
			fail("a multipart body is {\"multipart\": {\"<part>\": \"text or {field}\"}}")
		}
	}
	return errs
}

// secretOutsideValues says a body names a secret where deck does not fill it: a file or multipart body, or a key.
func secretOutsideValues(body json.RawMessage) bool {
	if !SecretRef.Match(body) {
		return false
	}
	v, err := DecodeValue(body)
	if err != nil {
		return true
	}
	if o, ok := v.(map[string]any); ok && (o["file"] != nil || o["multipart"] != nil) {
		return true
	}
	var inKey func(any) bool
	inKey = func(v any) bool {
		switch x := v.(type) {
		case map[string]any:
			for k, e := range x {
				if SecretRef.MatchString(k) || inKey(e) {
					return true
				}
			}
		case []any:
			return slices.ContainsFunc(x, inKey)
		}
		return false
	}
	return inKey(v)
}

func loopback(host string) bool {
	ip := net.ParseIP(host)
	return host == "localhost" || ip != nil && ip.IsLoopback()
}

// FitsTool checks that a tool command's input goes to its tool as it is: every command field is a tool
// field, and every field the tool requires the command requires too.
func FitsTool(c Command, name string, input json.RawMessage) error {
	cmd, tool := ObjectOf(c.InputSchema()), ObjectOf(input)
	var errs []error
	for _, f := range slices.Sorted(maps.Keys(cmd.Properties)) {
		if _, ok := tool.Properties[f]; !ok {
			errs = append(errs, fmt.Errorf("input field %q is not an input field of tool %q, which gets the command input as it is", f, name))
		}
	}
	for _, f := range tool.Required {
		if !slices.Contains(cmd.Required, f) {
			errs = append(errs, fmt.Errorf("tool %q requires input field %q, so the command must require it too", name, f))
		}
	}
	return errors.Join(errs...)
}

// FileFields are the input fields of a schema whose values point to files, one or a list, sorted.
func FileFields(input json.RawMessage) []string {
	o := ObjectOf(input)
	out := o.Format("file")
	for name, p := range o.Properties {
		if p.Items != nil && p.Items.Format == "file" && !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	slices.Sort(out)
	return out
}

// FieldsOf are the input fields of a format, such as json: text with JSON a tool sends on as the value itself.
func FieldsOf(input json.RawMessage, format string) []string { return ObjectOf(input).Format(format) }

// Auth is how an HTTP tool signs its calls: a secret in a header, an oauth2 sign-in, or the token a login tool gets.
type Auth struct {
	Type         string `json:"type"`
	Secret       string `json:"secret"`
	Header       string `json:"header"`
	Prefix       string `json:"prefix"`
	AuthURL      string `json:"auth_url"`
	TokenURL     string `json:"token_url"`
	ClientID     string `json:"client_id"`
	ClientSecret string `json:"client_secret"`
	// Token is the secret an oauth2 token is kept under, or the field of a login tool's answer that holds the token.
	Token  string   `json:"token"`
	Scopes []string `json:"scopes"`
	Tool   string   `json:"tool"`
}

// Kept is the secret deck keeps the token of a sign-in under: of oauth2 the secret it names, of a login its tool's.
func (a Auth) Kept() string {
	switch a.Type {
	case "oauth2":
		return a.Token
	case "login":
		return a.Tool + "_token"
	}
	return ""
}

// Login is the login tool that signs the calls of t, nil when t signs in no such way or names no tool of m.
func (m *Manifest) Login(t HTTPTool) *HTTPTool {
	a := t.AuthOf()
	if a.Type != "login" {
		return nil
	}
	i := slices.IndexFunc(m.Tools.HTTP, func(l HTTPTool) bool { return l.Name == a.Tool })
	if i < 0 {
		return nil
	}
	return &m.Tools.HTTP[i]
}

// SignsIn says the HTTP tool name is a login tool of m: deck calls it itself, so it is no command.
func (m *Manifest) SignsIn(name string) bool {
	return slices.ContainsFunc(m.Tools.HTTP, func(t HTTPTool) bool { a := t.AuthOf(); return a.Type == "login" && a.Tool == name })
}

// checkLogins checks each login auth: its tool is another HTTP tool of m that takes no input and signs in by no
// login itself, it names the field of the token, and its token's secret is no secret the module names.
func (m *Manifest) checkLogins() []error {
	var errs []error
	named := serverSecrets(m)
	for _, t := range m.Tools.HTTP {
		kept := t.AuthOf().Kept()
		named = append(named, slices.DeleteFunc(toolSecrets(t), func(n string) bool { return n == kept })...)
	}
	for _, t := range m.Tools.HTTP {
		a := t.AuthOf()
		if a.Type != "login" {
			continue
		}
		fail := func(format string, args ...any) {
			errs = append(errs, fmt.Errorf("http tool %q: auth login: "+format, append([]any{t.Name}, args...)...))
		}
		l := m.Login(t)
		switch {
		case l == nil:
			fail("%q is not an HTTP tool of this module", a.Tool)
		case l.Name == t.Name:
			fail("a tool does not sign itself in")
		case l.AuthOf().Type == "login" || l.AuthOf().Type == "oauth2":
			fail("the login tool %q signs in by no sign-in of its own", a.Tool)
		case len(ObjectOf(l.Input).Fields()) > 0 || placeholder.MatchString(l.URL+string(l.Body)):
			fail("the login tool %q takes no input: deck calls it with none", a.Tool)
		}
		if strings.TrimSpace(a.Token) == "" {
			fail("name in token the field of the login tool's JSON answer that holds the token")
		}
		if slices.Contains(named, a.Kept()) {
			fail("the token is kept as the secret %q, which the module names for another use", a.Kept())
		}
	}
	return errs
}

// AuthOf is the auth of the tool; a secret goes as Authorization: Bearer unless it names its header and prefix.
func (t HTTPTool) AuthOf() Auth {
	a := Auth{Header: "Authorization", Prefix: "Bearer "}
	_ = json.Unmarshal(t.Auth, &a)
	return a
}
