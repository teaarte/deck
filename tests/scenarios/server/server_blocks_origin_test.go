package server

import (
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"

	deckhome "deck2/internal/home"
)

// TestTheSecondOriginIsASubdomain: deck started with -blocks frames custom blocks from that name, not from port 8443
// of its public address; without -blocks port 8443 stays. spec: OPS-019
func TestTheSecondOriginIsASubdomain(t *testing.T) {
	t.Parallel()
	bin := buildDeck(t)
	public, blocks := "https://deck.example.test", "https://blocks.example.test"
	home := t.TempDir()
	d := runDeck(t, bin, home, []string{"-public", public, "-blocks", blocks})
	_, port, _ := net.SplitHostPort(strings.TrimPrefix(d.url, "http://"))
	p, _ := strconv.Atoi(port)
	side := "http://127.0.0.1:" + strconv.Itoa(p+1)
	noFollow := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	get := func(url, host string) *http.Response {
		req, _ := http.NewRequest(http.MethodGet, url, nil)
		req.Host = host
		r, err := noFollow.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		return r
	}
	if got := get(d.url+"/", "deck.example.test").Header.Get("Content-Security-Policy"); !strings.Contains(got, "; frame-src 'self' "+blocks+" blob:;") || strings.Contains(got, ":8443") {
		t.Fatalf("the client frames the subdomain and not port 8443: %q", got)
	}
	if r := get(d.url+"/custom", "deck.example.test"); r.Header.Get("Location") != blocks+"/sandbox.html" {
		t.Fatalf("the frame goes to the subdomain: %d %q", r.StatusCode, r.Header.Get("Location"))
	}
	r := get(side+"/sandbox.html", "blocks.example.test")
	if r.StatusCode != http.StatusOK || !strings.HasSuffix(r.Header.Get("Content-Security-Policy"), "frame-ancestors "+public) {
		t.Fatalf("the subdomain serves the proxy page, framed only by the public address: %d %q", r.StatusCode, r.Header.Get("Content-Security-Policy"))
	}
	if r := get(side+"/sandbox.html", "deck.example.test:8443"); r.StatusCode != http.StatusNotFound {
		t.Fatalf("port 8443 of the public address is no second origin: %d", r.StatusCode)
	}
	kept, err := os.ReadFile(deckhome.Layout(home).Origins())
	if err != nil || !strings.Contains(string(kept), `"side":"`+blocks+`"`) || strings.Contains(string(kept), ":8443") {
		t.Fatalf("the origins deck keeps name the subdomain, not port 8443: %s %v", kept, err)
	}

	plainHome := t.TempDir()
	runDeck(t, bin, plainHome, []string{"-public", public})
	kept, err = os.ReadFile(deckhome.Layout(plainHome).Origins())
	if err != nil || !strings.Contains(string(kept), `"side":"https://deck.example.test:8443"`) {
		t.Fatalf("without -blocks the second origin is port 8443: %s %v", kept, err)
	}
}
