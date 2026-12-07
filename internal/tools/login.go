package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"deck2/internal/egress"
	"deck2/internal/fault"
	"deck2/internal/manifest"
	"deck2/internal/registry"
	"deck2/internal/store/db"
)

// login is the sign-in of a tool by a login tool of its module, whose answer holds the token in a field.
type login struct {
	tool manifest.HTTPTool
	auth manifest.Auth
	act  registry.Actor
}

// loginToken is the token kept as the module's secret, got from the login tool first when none is kept or when the
// service refused stale, the token sent last; a token another call got meanwhile is taken as it is.
func (h *HTTP) loginToken(ctx context.Context, p db.Project, reach egress.Policy, l login, stale string) (string, error) {
	name := l.auth.Kept()
	lock := h.OAuth.lock(p, name)
	lock.Lock()
	defer lock.Unlock()
	kept, err := h.OAuth.Secrets(p.WorkspaceID, p.Name, name)
	if err != nil {
		kept = ""
	}
	if kept != "" && kept != stale {
		return kept, nil
	}
	token, err := h.signInBy(ctx, p, reach, l)
	if err != nil {
		return "", err
	}
	if _, err := h.OAuth.Swap(p.WorkspaceID, p.Name, name, kept, token); err != nil {
		return "", err
	}
	return token, nil
}

// signInBy calls the login tool with no input and reads the token from its JSON answer; no error carries the answer.
func (h *HTTP) signInBy(ctx context.Context, p db.Project, reach egress.Policy, l login) (string, error) {
	name := p.Name + "." + l.tool.Name
	o, err := h.request(ctx, l.act, p, l.tool, reach, map[string]any{})
	if err != nil {
		return "", err
	}
	resp, _, err := h.send(ctx, p, reach, o)
	if err != nil {
		return "", unreached(name, err, o.secrets)
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode >= 500:
		return "", fault.New(fault.Network, fmt.Sprintf("deck: the login tool %s answered HTTP %d", name, resp.StatusCode))
	case resp.StatusCode >= 400:
		return "", &ErrSignIn{Login: name, Why: fmt.Sprintf("it answered HTTP %d", resp.StatusCode)}
	}
	var answer map[string]any
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxJSON)).Decode(&answer); err != nil {
		return "", fault.New(fault.ResultInvalid, fmt.Sprintf("deck: the login tool %s answered no JSON object", name))
	}
	token, _ := answer[l.auth.Token].(string)
	if token == "" || strings.ContainsAny(token, "\r\n") {
		return "", fault.New(fault.ResultInvalid, fmt.Sprintf("deck: the answer of the login tool %s holds no token in its field %q", name, l.auth.Token))
	}
	return token, nil
}
