package modelproxy

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"deck2/internal/egress"
	"deck2/internal/fault"
	"deck2/internal/provider"
	"deck2/internal/registry"
	"deck2/internal/store"
	"deck2/internal/untrusted"
)

// Target is the API of a connection: where it is, the family it speaks (openai, google, anthropic, raw), its key and
// the transport that carries its calls, a local service's too.
type Target struct {
	URL       string
	API       string
	Key       string
	Transport http.RoundTripper
}

// Hop is one place a call of a model may go, in the order deck tries them.
type Hop struct {
	Target Target
	// Connection names the target, Name the model in deck's settings; Model is the name the API knows, which
	// replaces an @role the caller asked for.
	Connection, Name string
	Model            string
	// TPM and Context are the tokens a minute and of one request the model takes, Tools the tools of one request, 0
	// when not known; ToolsAt keeps the most tools the API said it takes.
	TPM, Context, Tools int64
	ToolsAt             func(ctx context.Context, n int64)
	// Local is a connection on the owner's hardware; Free is a model that costs nothing; Queue sends one call at a
	// time to its server, such as a local server of pictures that would time out the calls it holds.
	Local, Free, Queue bool
	// Options are the fields a call of a kind adds to the request of this model, such as language.
	Options map[string]any
	// Done keeps the call: the status the API answered (0 when the request never reached it, -1 when it broke off
	// after) and what it used, nil when it did not say.
	Done func(ctx context.Context, status int, u *provider.Usage)
	// Limited hears a usage limit the model answered, by its header and words, before Done; retry says the call goes to
	// the model once more in a moment.
	Limited func(ctx context.Context, h http.Header, words string) (retry bool)
	// Paused says the model went on a pause since the call was routed, by the limit of a model before it.
	Paused func(ctx context.Context) bool
}

// limitRetry is how long a call waits before it goes again to a model whose limit said no reset.
var limitRetry = 2 * time.Second

// Router finds where a call of a model goes for an actor: the model of deck's settings the request names on the
// connection; an @role names the models assigned to it, the fallbacks after the first.
type Router func(ctx context.Context, act registry.Actor, ask Ask) ([]Hop, error)

type routeKey struct{}

// route is what the proxy read of a call of a model and the hops it goes through.
type route struct {
	ask  Ask
	hops []Hop
}

// WithRoute is ctx with what a call of a model asks and the hops it goes through, so the rules of its command read
// and route it no second time.
func WithRoute(ctx context.Context, ask Ask, hops []Hop) context.Context {
	return context.WithValue(ctx, routeKey{}, route{ask, hops})
}

// RouteOf is what WithRoute gave ctx.
func RouteOf(ctx context.Context) (Ask, []Hop, bool) {
	r, ok := ctx.Value(routeKey{}).(route)
	return r.ask, r.hops, ok
}

// dropped are headers of the caller deck does not pass on: its own keys, cookies and how the body is packed.
var dropped = []string{Header, "Authorization", "X-Api-Key", "X-Goog-Api-Key", "Cookie", "Proxy-Authorization", "Accept-Encoding",
	"Connection", "Keep-Alive", "Te", "Trailer", "Transfer-Encoding", "Upgrade", "Content-Length", "Host"}

// Call is one request of a model API; Retry is the other way to ask the same when the API has no such path.
type Call struct {
	Method, Path, Query string
	Header              http.Header
	Body                []byte
	Retry               *Call
}

// Send makes one request under the API of t with deck's key in place of any the caller sent.
func Send(ctx context.Context, t Target, c Call) (*http.Response, error) {
	u, err := url.Parse(t.URL)
	if err != nil {
		return nil, err
	}
	if path := strings.TrimPrefix(c.Path, "/"); path != "" {
		u.Path = strings.TrimSuffix(u.Path, "/") + "/" + path
		u.RawPath = ""
	}
	q, _ := url.ParseQuery(c.Query)
	q.Del("key")
	for k, vs := range u.Query() {
		q[k] = vs
	}
	u.RawQuery = q.Encode()
	req, err := http.NewRequestWithContext(ctx, cmp.Or(c.Method, http.MethodPost), u.String(), bytes.NewReader(c.Body))
	if err != nil {
		return nil, err
	}
	for k, vs := range c.Header {
		req.Header[k] = vs
	}
	for _, h := range dropped {
		req.Header.Del(h)
	}
	if t.Key != "" {
		switch t.API {
		case "google":
			req.Header.Set("X-Goog-Api-Key", t.Key)
		case "anthropic":
			req.Header.Set("X-Api-Key", t.Key)
			if req.Header.Get("Anthropic-Version") == "" {
				req.Header.Set("Anthropic-Version", "2023-06-01")
			}
		default:
			req.Header.Set("Authorization", "Bearer "+t.Key)
		}
	}
	if t.Transport == nil {
		return nil, fault.New(fault.ModelUnavailable, "deck: no transport carries the calls of "+t.URL)
	}
	return t.Transport.RoundTrip(req)
}

// SendHops makes the call each hop builds, in order, past one unsent, a 429 or a 5xx; the last one goes again once
// after a limit its Limited says to retry. The usage of the answer reaches the Done of its hop when its body closes.
func SendHops(ctx context.Context, hops []Hop, build func(Hop) (Call, error)) (*http.Response, Hop, error) {
	resp, i, err := sendHops(ctx, hops, build)
	if i < 0 {
		return resp, Hop{}, err
	}
	return resp, hops[i], err
}

// unread is a failure of a model whose answer deck could not read.
type unread struct{ *fault.F }

func (u unread) Unwrap() error { return u.F }

// Unread is the failure of a model that answered what deck cannot read, such as text that is not JSON: model.unavailable,
// and ReadHops hands the call on to the next hop.
func Unread(text string) error { return unread{fault.New(fault.ModelUnavailable, text)} }

// ReadHops is SendHops with the answer read into a result: an Unread answer hands the call on to the next hop; when
// no next hop takes it, by its limits or its build, the call fails with that answer first.
func ReadHops[T any](ctx context.Context, hops []Hop, build func(Hop) (Call, error), read func(Hop, *http.Response) (T, error)) (T, Hop, error) {
	var zero T
	var bad error
	var badHop Hop
	for {
		var built error
		resp, i, err := sendHops(ctx, hops, func(h Hop) (Call, error) { c, err := build(h); built = err; return c, err })
		switch {
		case err != nil && bad != nil && (i < 0 || built != nil):
			return zero, badHop, errors.Join(bad, err)
		case err != nil && i < 0:
			return zero, Hop{}, err
		case err != nil:
			return zero, hops[i], err
		}
		out, err := read(hops[i], resp)
		var u unread
		if err != nil && i < len(hops)-1 && errors.As(err, &u) {
			bad, badHop, hops = err, hops[i], hops[i+1:]
			continue
		}
		return out, hops[i], err
	}
}

// sendHops is SendHops with the index of the hop that answered or failed, -1 for none.
func sendHops(ctx context.Context, hops []Hop, build func(Hop) (Call, error)) (*http.Response, int, error) {
	var last error = registry.Invalid("no model to call")
	again := -1
	for i := 0; i < len(hops); i++ {
		h := hops[i]
		c, err := build(h)
		if err != nil {
			return nil, i, err
		}
		if past := h.past(c.Body); past != "" {
			last = fault.New(fault.ModelLimit, past)
			continue
		}
		if h.Paused != nil && h.Paused(ctx) {
			last = fault.New(fault.ModelLimit, fmt.Sprintf("deck: %s went on the pause of a limit during the call", h.Name))
			continue
		}
		release, waited, err := queued(ctx, h)
		if err != nil {
			return nil, i, err
		}
		watch := store.Start()
		resp, err := Send(ctx, h.Target, c)
		if err == nil && c.Retry != nil && (resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusMethodNotAllowed) {
			_ = resp.Body.Close()
			resp, err = Send(ctx, h.Target, *c.Retry)
		}
		if err != nil {
			release()
			text := fmt.Sprintf("deck: %s: %v", h.Connection, err)
			if h.Queue {
				text = fmt.Sprintf("deck: the local model %s did not answer in %s (%d calls waited for it before): %v", h.Name, watch.Elapsed().Round(time.Second), waited, err)
			}
			last = fault.New(fault.ModelUnavailable, text)
			if egress.Unsent(err) {
				h.Done(ctx, 0, nil)
				continue
			}
			h.Done(ctx, -1, nil)
			return nil, i, last
		}
		if past := pastMinute(resp); past != "" {
			// A request past what the model takes a minute: the next model takes it, and the model waits for nothing.
			release()
			h.Done(ctx, resp.StatusCode, nil)
			last = fault.New(fault.ModelLimit, fmt.Sprintf("deck: %s answered %s: %s", h.Connection, resp.Status, past))
			continue
		}
		if n := toolsPast(resp, c.Body); n > 0 {
			// A request with more tools than the model takes: it learns its limit, and the next model takes it.
			release()
			h.Done(ctx, resp.StatusCode, nil)
			if h.ToolsAt != nil {
				h.ToolsAt(ctx, n)
			}
			last = fault.New(fault.ModelLimit, fmt.Sprintf("deck: %s takes at most %d tools a request", h.Name, n))
			continue
		}
		if limit := fault.OfStatus(fault.ModelStatus(resp.StatusCode), true) == fault.ModelLimit; limit && h.Limited != nil {
			raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
			_ = resp.Body.Close()
			// A next model takes the call in place of the retry.
			more := goesOn(ctx, hops[i+1:])
			retry := h.Limited(ctx, resp.Header, string(raw)) && again != i && !more
			if retry || more {
				release()
				h.Done(ctx, resp.StatusCode, nil)
				last = fault.New(fault.ModelLimit, fmt.Sprintf("deck: %s answered %s: %s", h.Connection, resp.Status, untrusted.Cut(strings.TrimSpace(string(raw)), 500)))
				if retry {
					again = i
					select {
					case <-ctx.Done():
						return nil, i, ctx.Err()
					case <-time.After(limitRetry):
					}
					i--
				}
				continue
			}
			resp.Body = io.NopCloser(bytes.NewReader(raw))
		}
		if Fallible(resp.StatusCode) && goesOn(ctx, hops[i+1:]) {
			raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
			_ = resp.Body.Close()
			release()
			h.Done(ctx, resp.StatusCode, nil)
			last = fault.New(fault.ModelUnavailable, fmt.Sprintf("deck: %s answered %s: %s", h.Connection, resp.Status, untrusted.Cut(strings.TrimSpace(string(raw)), 500)))
			continue
		}
		done, status := context.WithoutCancel(ctx), resp.StatusCode
		resp.Body = &releasing{metered(resp.Body, watch, chars(c.Body), func(u *provider.Usage) { h.Done(done, status, u) }), release}
		return resp, i, nil
	}
	return nil, -1, last
}

// goesOn says a call may go on to one of the hops after the one that failed: one not paused since it was routed.
func goesOn(ctx context.Context, after []Hop) bool {
	for _, h := range after {
		if h.Paused == nil || !h.Paused(ctx) {
			return true
		}
	}
	return false
}

// bytesPerToken is how deck guesses the tokens of a request before it goes: four bytes a token.
const bytesPerToken = 4

// past says why a request of body is past a limit of the model of h, empty when it is not or the model has none.
func (h Hop) past(body []byte) string {
	n := int64(len(body) / bytesPerToken)
	if h.Tools > 0 {
		if t := tools(body); t > h.Tools {
			return fmt.Sprintf("deck: the request with %d tools is past the %d tools a request of %s takes", t, h.Tools, h.Name)
		}
	}
	switch {
	case h.Context > 0 && n > h.Context:
		return fmt.Sprintf("deck: the request of about %d tokens is past the %d tokens a request of %s holds", n, h.Context, h.Name)
	case h.TPM > 0 && n > h.TPM:
		return fmt.Sprintf("deck: the request of about %d tokens is past the %d tokens a minute %s takes", n, h.TPM, h.Name)
	}
	return ""
}

// tools counts the tools of a request: the functions of a Gemini tool each, any other tool as one.
func tools(body []byte) int64 {
	var req struct {
		Tools []struct {
			Functions []json.RawMessage `json:"functionDeclarations"`
		} `json:"tools"`
	}
	if json.Unmarshal(body, &req) != nil {
		return 0
	}
	var n int64
	for _, t := range req.Tools {
		n += max(1, int64(len(t.Functions)))
	}
	return n
}

// toolLimit finds the most tools an API says a request takes, as "'tools': maximum number of items is 128"; a path
// into one tool (tools[0].function.name) is no count of tools.
var toolLimit = regexp.MustCompile(`(?is)\btools\b[^\[].{0,79}?\bmaxim\w*\D{0,40}?(\d+)(\s*\w*)`)

// toolsPast is the most tools a 400 of a model API says it takes when the request of body carried more, closing it;
// any other answer it leaves whole.
func toolsPast(resp *http.Response, body []byte) int64 {
	if resp.StatusCode != http.StatusBadRequest {
		return 0
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
	if m := toolLimit.FindSubmatch(raw); m != nil && !bytes.HasPrefix(bytes.ToLower(bytes.TrimSpace(m[2])), []byte("token")) {
		if n, err := strconv.ParseInt(string(m[1]), 10, 64); err == nil && n > 0 && tools(body) > n {
			_ = resp.Body.Close()
			return n
		}
	}
	resp.Body = struct {
		io.Reader
		io.Closer
	}{io.MultiReader(bytes.NewReader(raw), resp.Body), resp.Body}
	return 0
}

// tokensAMinute are the words of a 429 past the tokens a minute of a model, as groq's "tokens per minute (TPM)".
var tokensAMinute = regexp.MustCompile(`(?i)\btpm\b|tokens per minute`)

// pastMinute is the words of a 413 of a model API past its limit per minute, or of a 429 past its tokens a minute,
// which it closes; any other answer it leaves whole, a 413 past another rate as a 429.
func pastMinute(resp *http.Response) string {
	if resp.StatusCode != http.StatusRequestEntityTooLarge && resp.StatusCode != http.StatusTooManyRequests {
		return ""
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
	past := tokensAMinute.Match(raw)
	if resp.StatusCode == http.StatusRequestEntityTooLarge {
		st := fault.ModelAnswer(resp.StatusCode, raw)
		if past = st == fault.PastMinute; !past {
			resp.StatusCode = st
		}
	}
	if !past {
		resp.Body = struct {
			io.Reader
			io.Closer
		}{io.MultiReader(bytes.NewReader(raw), resp.Body), resp.Body}
		return ""
	}
	_ = resp.Body.Close()
	return untrusted.Cut(strings.TrimSpace(string(raw)), 500)
}

// queues hold the one call at a time of a queued hop, by the server of its connection.
var queues sync.Map

type queue struct {
	slot    chan struct{}
	waiting atomic.Int64
}

// queued waits for the turn of a queued hop at its server; release ends it, waited is how many calls were ahead.
func queued(ctx context.Context, h Hop) (release func(), waited int64, err error) {
	if !h.Queue {
		return func() {}, 0, nil
	}
	server := h.Target.URL
	if u, err := url.Parse(h.Target.URL); err == nil && u.Host != "" {
		server = u.Host
	}
	v, _ := queues.LoadOrStore(server, &queue{slot: make(chan struct{}, 1)})
	q := v.(*queue)
	waited = q.waiting.Add(1) - 1 + int64(len(q.slot))
	defer q.waiting.Add(-1)
	select {
	case q.slot <- struct{}{}:
		return sync.OnceFunc(func() { <-q.slot }), waited, nil
	case <-ctx.Done():
		return nil, waited, fmt.Errorf("deck: the call waited for the local model %s behind %d others until it was cut: %w", h.Name, waited, context.Cause(ctx))
	}
}

// releasing ends the turn of a queued hop when its answer closes.
type releasing struct {
	io.ReadCloser
	release func()
}

func (r *releasing) Close() error {
	err := r.ReadCloser.Close()
	r.release()
	return err
}

// Fallible reports whether a hop's answer is an explicit refusal a fallback may take over: a limit or a fault of
// the service, not an answer about the request.
func Fallible(status int) bool {
	t := fault.OfStatus(fault.ModelStatus(status), true)
	return t == fault.ModelLimit || t == fault.ModelUnavailable
}

// ServeHops serves one call of a model through the hops and passes the answer on as it comes; replace puts the
// model of each hop in the body.
func ServeHops(w http.ResponseWriter, r *http.Request, path string, body []byte, replace bool, hops []Hop) {
	resp, _, err := SendHops(r.Context(), hops, func(h Hop) (Call, error) {
		b := body
		if replace {
			b = WithModel(body, h.Model)
		}
		return Call{Method: r.Method, Path: path, Query: r.URL.RawQuery, Header: r.Header, Body: b}, nil
	})
	if err != nil {
		if fault.Status(err) == http.StatusTooManyRequests {
			w.Header().Set(provider.PastLimit, "1")
		}
		http.Error(w, err.Error(), fault.Status(err))
		return
	}
	defer resp.Body.Close()
	for k, vs := range resp.Header {
		if k != "Content-Length" && k != "Connection" && k != "Transfer-Encoding" {
			w.Header()[k] = vs
		}
	}
	w.WriteHeader(fault.ModelStatus(resp.StatusCode))
	flush(w, resp.Body)
}

// flush copies an answer as it comes, so a stream of events reaches the caller event by event.
func flush(w http.ResponseWriter, body io.Reader) {
	f, _ := w.(http.Flusher)
	buf := make([]byte, 32<<10)
	for {
		n, err := body.Read(buf)
		if n > 0 {
			if _, werr := w.Write(buf[:n]); werr != nil {
				return
			}
			if f != nil {
				f.Flush()
			}
		}
		if err != nil {
			return
		}
	}
}
