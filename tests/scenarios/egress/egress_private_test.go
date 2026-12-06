package egress

import (
	"net"
	"net/http"
	"strings"
	"testing"

	"deck2/internal/egress"
	"deck2/tests/harness"
)

// TestAStandInIsPublicOnlyInItsTest: a stand-in of a public service is public only in its test, a private one never;
// an AsLocal name leads to its service, of the local network not loopback, only in its test, and is not public.
func TestAStandInIsPublicOnlyInItsTest(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	page := func(w http.ResponseWriter, r *http.Request, n int) {
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte("the page"))
	}
	srv := harness.NewService(t, page, harness.Private())
	fetch := func(url string) (int, string) {
		code, out := e.Call("deck.web_fetch", map[string]any{"url": url})
		return code, string(out)
	}

	if code, out := fetch(srv.URL); code < 400 || !strings.Contains(out, "not a public address") {
		t.Fatalf("a private service is refused from the start: %d %s", code, out)
	}
	t.Run("public", func(t *testing.T) {
		egress.AsPublic(t, srv.Listener.Addr().String())
		if code, out := fetch(srv.URL); code >= 400 || !strings.Contains(out, "the page") {
			t.Fatalf("a stand-in of a public service answers inside its test: %d %s", code, out)
		}
	})
	if code, out := fetch(srv.URL); code < 400 || !strings.Contains(out, "not a public address") {
		t.Fatalf("after its test the stand-in is private again: %d %s", code, out)
	}

	_, port, _ := net.SplitHostPort(srv.Listener.Addr().String())
	named := "http://nas.deck-test.invalid:" + port + "/"
	t.Run("local", func(t *testing.T) {
		egress.AsLocal(t, "nas.deck-test.invalid", srv.Listener.Addr().String())
		code, out := fetch(named)
		if code < 400 || !strings.Contains(out, "resolves to 127.0.0.1, not a public address but an address of the local network") {
			t.Fatalf("a local stand-in resolves to its service, of the local network and not public: %d %s", code, out)
		}
	})
	loop := "http://localhost:" + port + "/"
	if code, out := fetch(loop); code < 400 || !strings.Contains(out, "an address of deck's own machine") {
		t.Fatalf("the same address by another name is loopback: %d %s", code, out)
	}
	if code, out := fetch(named); code < 400 || strings.Contains(out, "127.0.0.1") {
		t.Fatalf("after its test the local name resolves no more: %d %s", code, out)
	}
	if n := len(srv.Requests()); n != 1 {
		t.Fatalf("only the public stand-in was read: %d requests", n)
	}
}
