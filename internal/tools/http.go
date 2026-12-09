package tools

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"time"

	"deck2/internal/egress"
	"deck2/internal/fault"
	"deck2/internal/files"
	"deck2/internal/home"
	"deck2/internal/manifest"
	"deck2/internal/registry"
	"deck2/internal/store/db"
	"deck2/internal/untrusted"
)

const (
	maxJSON = 10 << 20
	maxFile = 1 << 30
)

// HTTP turns the HTTP tools of manifests into registry commands. Secrets go into the request deck sends: the
// journal keeps the call's input, the caller gets the response with their forms masked.
type HTTP struct {
	Secrets func(workspace int64, project, name string) (string, error)
	Home    home.Layout
	OAuth   *OAuth
	// Resolve finds a file an input points to for a process of a project.
	Resolve func(ctx context.Context, project, process int64, ref string) (files.Ref, error)
	// Health records the health of a tool; SignIn asks the owner to sign in to a tool's service again.
	Health func(ctx context.Context, p db.Project, tool, status, text string)
	SignIn func(ctx context.Context, p db.Project, tool, why string)
}

// Command is the registry command of an HTTP tool of p signed by the login tool signs, if any: it reaches its host when
// public and the hosts p holds the network of; a call needs the tool's right, and one that sends is the gateway's.
func (h *HTTP) Command(p db.Project, t manifest.HTTPTool, signs *manifest.HTTPTool, reach egress.Policy) *registry.Command {
	print := manifest.ToolPrint(t, signs)
	right, subject := manifest.ToolRight(t, signs)
	need := registry.Need{Right: right, Subject: subject, Print: print}
	if right == manifest.Network {
		need.Print = ""
	}
	send := h.handler(p, t, signs, reach)
	c := registry.Loose(p.Name+"."+t.Name, cmp.Or(t.Title, t.Name), t.Description, registry.Everyone, t.Input, registry.Unsent(send))
	if right == manifest.Send {
		c.Sends(send)
	}
	c.Result, c.ProjectID = t.Result, p.ID
	c.Gate = outside(func(_ context.Context, _ registry.At, input json.RawMessage) registry.Subject {
		return registry.Subject{Print: print, Where: t.Method + " " + target(t, input)}
	}, func(registry.Subject) registry.Need { return need })
	c.Gate.Undo, c.Gate.Term = undoOf(p.Name, t.Undo), time.Duration(t.ConfirmTTLMinutes)*time.Minute
	return c
}

func (h *HTTP) handler(p db.Project, t manifest.HTTPTool, signs *manifest.HTTPTool, reach egress.Policy) registry.Sender {
	name := p.Name + "." + t.Name
	return func(ctx context.Context, act registry.Actor, raw json.RawMessage) (any, registry.Sent, error) {
		var out registry.Sent
		in, err := manifest.DecodeObject(raw)
		if err != nil {
			return nil, out, registry.Invalid("input of %s: %v", name, err)
		}
		req, err := h.request(ctx, act, p, t, reach, in)
		if fault.Status(err) == http.StatusBadGateway {
			h.health(ctx, p, name, "error", err.Error())
		}
		if err != nil {
			return nil, out, err
		}
		if a := t.AuthOf(); a.Type == "login" {
			if signs == nil {
				return nil, out, registry.Invalid("%s signs in by the tool %s, which its module lacks", name, a.Tool)
			}
			req.login = &login{tool: *signs, auth: a, act: act}
		}
		resp, reached, err := h.send(ctx, p, reach, req)
		if err != nil {
			var signIn *ErrSignIn
			switch {
			case errors.As(err, &signIn) && signIn.Login != "":
				h.health(ctx, p, name, "needs_login", err.Error())
			case errors.As(err, &signIn):
				h.signIn(ctx, p, name, signIn.Why)
			default:
				err = unreached(name, err, req.secrets)
				h.health(ctx, p, name, "error", err.Error())
			}
			if reached {
				out.Reached = registry.Lost
			}
			return nil, out, err
		}
		defer resp.Body.Close()
		v, ext, err := h.response(act, t, resp, req.secrets)
		if resp.StatusCode >= 500 {
			h.health(ctx, p, name, "error", err.Error())
		} else {
			h.health(ctx, p, name, "ok", "")
		}
		return v, registry.Sent{Reached: registry.Answered, At: ext}, err
	}
}

// unreached is the failure of a call of tool that got no answer, without the call's secrets: of the type the error
// carries, else the network's.
func unreached(tool string, err error, secrets []string) error {
	if fault.Refusal(err) != nil {
		return err
	}
	t := fault.Network
	if f := fault.Failure(err); f != nil {
		t = f.Type
	}
	return fault.New(t, "deck: "+tool+": "+untrusted.Redact(err.Error(), secrets))
}

// statusType is the type of the failure of a tool whose service answered an HTTP status of 400 or more.
func statusType(status int) string {
	switch t := fault.OfStatus(status, false); {
	case status >= 500:
		return fault.Network
	case t == fault.Network || t == fault.InputInvalid:
		return t
	}
	return fault.ToolStatus
}

func (h *HTTP) health(ctx context.Context, p db.Project, tool, status, text string) {
	if h.Health != nil {
		h.Health(ctx, p, tool, status, text)
	}
}

func (h *HTTP) signIn(ctx context.Context, p db.Project, tool, why string) {
	h.health(ctx, p, tool, "needs_login", why)
	if h.SignIn != nil {
		h.SignIn(ctx, p, tool, why)
	}
}

// segment escapes a value for one path segment, so it cannot climb up the path either.
func segment(v string) string {
	if v == "." || v == ".." {
		return strings.ReplaceAll(v, ".", "%2E")
	}
	return url.PathEscape(v)
}

// fill puts input fields and secrets into a body template: a string that is exactly {field} takes the field as it is
// and is left out when the input has no such field; other strings get fields as text and $secret.<name> as its value.
func fill(v any, in map[string]any, secret func(string) string) any {
	switch x := v.(type) {
	case string:
		if m := field.FindStringSubmatch(x); m != nil && m[0] == x {
			return in[m[1]]
		}
		return headerRef.ReplaceAllStringFunc(x, func(m string) string {
			if name, ok := strings.CutPrefix(m, manifest.SecretPrefix); ok {
				return secret(name)
			}
			return fmt.Sprint(in[m[1:len(m)-1]])
		})
	case map[string]any:
		out := map[string]any{}
		for k, e := range x {
			if f := fill(e, in, secret); f != nil {
				out[k] = f
			}
		}
		return out
	case []any:
		out := make([]any, 0, len(x))
		for _, e := range x {
			out = append(out, fill(e, in, secret))
		}
		return out
	}
	return v
}

// response turns an answer into the tool result: JSON by the result schema or text, or a body saved as a file in the
// results folder of the calling process; each without the call's secrets, a binary one that holds one refused.
func (h *HTTP) response(act registry.Actor, t manifest.HTTPTool, resp *http.Response, secrets []string) (any, string, error) {
	forms := untrusted.Forms(secrets)
	ct, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	jsonish := ct == "application/json" || strings.HasSuffix(ct, "+json")
	if resp.StatusCode >= 400 || jsonish || strings.HasPrefix(ct, "text/") || resp.ContentLength == 0 {
		b, err := io.ReadAll(io.LimitReader(resp.Body, maxJSON+1))
		if err != nil {
			return nil, "", fault.New(fault.Network, fmt.Sprintf("deck: %s: reading the answer: %v", t.Name, err))
		}
		big := len(b) > maxJSON
		b, _ = untrusted.NewMask(forms, nil).Push(b, true)
		b = b[:min(len(b), maxJSON)]
		if resp.StatusCode >= 400 {
			return nil, "", fault.With(statusType(resp.StatusCode), fmt.Sprintf("deck: %s answered HTTP %d", t.Name, resp.StatusCode),
				fmt.Sprintf("status %d; answer: %s", resp.StatusCode, untrusted.Cut(string(b), 2000)))
		}
		if big {
			return nil, "", fault.New(fault.ResultInvalid, fmt.Sprintf("deck: %s answered more than %d MB of text; deck does not pass on a cut answer", t.Name, maxJSON>>20))
		}
		if !jsonish {
			return map[string]any{"status": resp.StatusCode, "text": string(b)}, "", nil
		}
		v, err := manifest.DecodeValue(b)
		if err != nil {
			return nil, "", fault.With(fault.ResultInvalid, fmt.Sprintf("deck: %s answered JSON that does not parse", t.Name),
				fmt.Sprintf("%v; answer: %s", err, untrusted.Cut(string(b), 1000)))
		}
		ext := ""
		if o, ok := v.(map[string]any); ok && o["id"] != nil {
			ext = fmt.Sprint(o["id"])
		}
		if len(t.Result) > 0 {
			if err := manifest.CheckValue(t.Result, v); err != nil {
				return v, ext, fault.With(fault.ResultInvalid, fmt.Sprintf("deck: the answer of %s does not match its result schema: %v", t.Name, err),
					"answer: "+untrusted.Cut(string(b), 1000))
			}
		}
		return v, ext, nil
	}
	name, n, err := files.Save(h.Home, act.ProcessID, t.Name, ct, untrusted.Reader(resp.Body, forms, holds(ct)), maxFile)
	if err != nil {
		return nil, "", err
	}
	return map[string]any{"file": name, "type": ct, "size": n}, "", nil
}

// textual says an answer of a media type is text, whose secrets deck replaces rather than refusing it.
func textual(ct string) bool {
	return strings.HasPrefix(ct, "text/") || ct == "application/json" || strings.HasSuffix(ct, "+json") ||
		ct == "application/xml" || strings.HasSuffix(ct, "+xml") || ct == "application/x-www-form-urlencoded" ||
		ct == "application/javascript" || ct == "application/yaml"
}

// errHolds refuses a binary answer that holds a secret of the call.
var errHolds = errors.New("the answer holds a secret of the call, and it is not text deck can cut it out of, so deck does not keep it")

// holds is the refusal of an answer of a media type that holds a secret: none for text, whose secrets deck replaces.
func holds(ct string) error {
	if textual(ct) {
		return nil
	}
	return errHolds
}

// outside is the gate of a tool: what a call acts on, the one right it needs on that, and text it brings back from
// outside deck.
func outside(subject func(context.Context, registry.At, json.RawMessage) registry.Subject, need func(registry.Subject) registry.Need) registry.Gate {
	return registry.Gate{
		Subject: subject,
		Needs: func(_ context.Context, _ registry.Actor, s registry.Subject, _ json.RawMessage) ([]registry.Need, error) {
			return []registry.Need{need(s)}, nil
		},
		Brings: registry.FromOutside}
}

// undoOf is the undo of a call of a command or tool of a module that names one: the call of that one with the same
// input; nil when it names none.
func undoOf(project, undo string) func(context.Context, int64, json.RawMessage) (string, json.RawMessage, bool) {
	if undo == "" {
		return nil
	}
	return func(_ context.Context, _ int64, input json.RawMessage) (string, json.RawMessage, bool) {
		return project + "." + undo, input, true
	}
}

// UndoOf is undoOf for the commands of a module.
func UndoOf(project, undo string) func(context.Context, int64, json.RawMessage) (string, json.RawMessage, bool) {
	return undoOf(project, undo)
}
