package runs

import (
	"bytes"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"deck2/internal/provider"
	"deck2/tests/harness"
)

// syncBuffer is the standard logger's output a test reads while deck writes it.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// TestAClosedTurnLogsNoProxyError: a turn that ends while its call to deck's MCP door waits leaves no proxy error in
// the log; a call through the door to a gateway that is gone answers 502 from deck. spec: DGATE-017, DEXT-009
func TestAClosedTurnLogsNoProxyError(t *testing.T) {
	logged := &syncBuffer{}
	prev := log.Writer()
	log.SetOutput(logged)
	t.Cleanup(func() { log.SetOutput(prev) })

	c := harness.NewCLI(t)
	c.Stream(0, "ok.jsonl")
	c.Before(`url=$(sed -n 's/.*"url":"\([^"]*\)".*/\1/p' "$c/mcpconfig")
DECK_FAKE_MCP=approve '` + harness.Fakes + `' "$url" AskUserQuestion '{"questions":[{"question":"Which color should the report use?"}]}'`)
	e := harness.New(t, harness.WithCLI(c))
	id := e.Run(e.Project("plain", harness.Declared(harness.OnLogin(harness.PlainManifest))), "work")
	a := e.WaitAsk()
	e.Must("deck.process_stop", map[string]any{"process": id}, nil)
	e.WaitState(id, "stopped", "done", "error")
	e.Until("the ask of the stopped turn to close", func() bool {
		for _, o := range e.Asks() {
			if o.ID == a.ID {
				return false
			}
		}
		return true
	})
	e.Restart()
	if strings.Contains(logged.String(), "proxy error") {
		t.Fatalf("want no proxy error logged for a call whose turn ended:\n%s", logged.String())
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	gone := &url.URL{Scheme: "http", Host: ln.Addr().String(), Path: "/mcp"}
	_ = ln.Close()
	w := httptest.NewRecorder()
	provider.MCP(gone).ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader("{}")))
	if w.Code != http.StatusBadGateway || !strings.HasPrefix(w.Body.String(), "deck:") {
		t.Fatalf("want a call to a gone gateway answered 502 from deck: %d %q", w.Code, w.Body.String())
	}
}
