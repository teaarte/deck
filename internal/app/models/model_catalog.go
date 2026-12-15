package models

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"deck2/internal/modelproxy"
	"deck2/internal/store"
	"deck2/internal/store/db"
	"deck2/internal/untrusted"
)

// inList is a model the list of a connection's API names, with what OpenRouter's list says of it.
type inList struct {
	ID      string         `json:"id"`
	Name    string         `json:"name"`
	Pricing map[string]any `json:"pricing"`
	Arch    struct {
		Output []string `json:"output_modalities"`
	} `json:"architecture"`
}

// kind is the kind of a inList model by what it outputs; empty when its list does not say.
func (l inList) kind() string {
	switch out := l.Arch.Output; {
	case slices.Contains(out, "video"):
		return RoleVideo
	case slices.Contains(out, "image"):
		return RoleImage
	case slices.Contains(out, "audio"):
		return RoleTTS
	case len(out) > 0:
		return RoleText
	}
	return ""
}

// list reads the models the API of connection c lists through the transport of its Target, with the HTTP status of
// the answer, 0 when none came. spec: MDL-045, DMDL-029
func (s *Service) list(ctx context.Context, workspace int64, c db.Connection) ([]inList, int, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	resp, err := s.ask(ctx, workspace, c, "models", false)
	if err != nil {
		return nil, statusOf(resp), err
	}
	defer resp.Body.Close()
	body := io.LimitReader(resp.Body, 32<<20)
	// OpenAI's, Anthropic's and OpenRouter's lists are data; Google's is models, each named models/<id>.
	var got struct {
		Data   []inList `json:"data"`
		Models []inList `json:"models"`
	}
	if err := json.NewDecoder(body).Decode(&got); err != nil {
		return nil, resp.StatusCode, fmt.Errorf("its list of models does not read: %w", err)
	}
	for _, m := range got.Models {
		m.ID = cmp.Or(m.ID, strings.TrimPrefix(m.Name, "models/"))
		got.Data = append(got.Data, m)
	}
	return slices.DeleteFunc(got.Data, func(m inList) bool { return m.ID == "" }), resp.StatusCode, nil
}

// ListModels are the ids of the models the API of connection c lists, with the HTTP status of the answer, 0 when
// none came; it is the check of a connection's key.
func (s *Service) ListModels(ctx context.Context, workspace int64, c db.Connection) ([]string, int, error) {
	list, status, err := s.list(ctx, workspace, c)
	ids := make([]string, len(list))
	for i, m := range list {
		ids[i] = m.ID
	}
	return ids, status, err
}

// Asks is the HTTP status of a GET of path on the API of connection c, with its key or, bare, without; 0 when none
// came, as for bare on a connection with no key. spec: MDL-045
func (s *Service) Asks(ctx context.Context, workspace int64, c db.Connection, path string, bare bool) (int, error) {
	if bare && strings.TrimSpace(s.Key(workspace, c.Name)) == "" {
		return 0, fmt.Errorf("%s has no key", c.Name)
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	resp, err := s.ask(ctx, workspace, c, path, bare)
	if err == nil {
		_ = resp.Body.Close()
	}
	return statusOf(resp), err
}

// ask GETs path on the API of connection c through the transport of its Target, with its key unless bare; an answer
// other than 200 is an error of its status and what it said, its response kept for the status.
func (s *Service) ask(ctx context.Context, workspace int64, c db.Connection, path string, bare bool) (*http.Response, error) {
	key := ""
	if !bare {
		key = strings.TrimSpace(s.Key(workspace, c.Name))
	}
	resp, err := modelproxy.Send(ctx, s.target(ctx, c, key), modelproxy.Call{Method: http.MethodGet, Path: path})
	if err != nil || resp.StatusCode == http.StatusOK {
		return resp, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<10))
	var said struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	_ = json.Unmarshal(raw, &said)
	return resp, fmt.Errorf("%s: %s", resp.Status, untrusted.Short(cmp.Or(said.Error.Message, string(raw)), 200))
}

// statusOf is the HTTP status of an answer, 0 for none.
func statusOf(resp *http.Response) int {
	if resp == nil {
		return 0
	}
	return resp.StatusCode
}

// Catalog reads the price and kind of a model from OpenRouter's list of its connection; a zero is free only for a model
// of text or one named free, since a song or a picture may cost what no field of the catalog says.
func (s *Service) Catalog(ctx context.Context, workspace int64, c db.Connection, model string) (db.AddModelParams, bool) {
	var out db.AddModelParams
	list, _, err := s.list(ctx, workspace, c)
	if err != nil {
		return out, false
	}
	perMillion := func(v string) sql.NullFloat64 {
		f, err := strconv.ParseFloat(v, 64)
		return sql.NullFloat64{Float64: f * 1e6, Valid: err == nil && f > 0}
	}
	for _, d := range list {
		if d.ID != model {
			continue
		}
		price := func(k string) string { v, _ := d.Pricing[k].(string); return v }
		out.InputUsd, out.OutputUsd = perMillion(price("prompt")), perMillion(price("completion"))
		if f, err := strconv.ParseFloat(price("request"), 64); err == nil && f > 0 {
			out.CallUsd = sql.NullFloat64{Float64: f, Valid: true}
		}
		free := strings.HasSuffix(d.ID, ":free") || len(d.Pricing) > 0 && !slices.ContainsFunc(d.Arch.Output, func(m string) bool { return m != "text" })
		for k := range d.Pricing {
			if f, err := strconv.ParseFloat(price(k), 64); err == nil && f != 0 {
				free = false
			}
		}
		out.Free = store.Bool(free)
		out.Kind = d.kind()
		return out, true
	}
	return out, false
}
