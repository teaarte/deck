package server

import (
	"crypto/sha256"
	"encoding/base64"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"deck2/internal/app"
	"deck2/internal/auth"
	deckhome "deck2/internal/home"
	"deck2/tests/harness"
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

// TestAShaderFrameHasNoWayOut: a shader's frame is served on the second origin, framed by the client's origin, with
// default-src 'none', no connect-src and its one script by hash; the main origin refuses it. spec: SCR-008, DSCR-012
func TestAShaderFrameHasNoWayOut(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	noFollow := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	get := func(base, path string) (*http.Response, string) {
		req, _ := http.NewRequest(http.MethodGet, base+path, nil)
		req.Host = strings.TrimPrefix(strings.Replace(base, "127.0.0.1", "deck.localhost", 1), "http://")
		r, err := noFollow.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(r.Body)
		r.Body.Close()
		return r, string(b)
	}
	side := strings.Replace(e.Side, "127.0.0.1", "deck.localhost", 1)
	if r, _ := get(e.URL, "/shader"); r.StatusCode != http.StatusFound || r.Header.Get("Location") != side+"/shader.html" {
		t.Fatalf("the client's shader frame goes to the second origin: %d %q", r.StatusCode, r.Header.Get("Location"))
	}
	r, page := get(e.Side, "/shader.html")
	csp := r.Header.Get("Content-Security-Policy")
	scripts := regexp.MustCompile(`(?s)<script>(.*?)</script>`).FindAllStringSubmatch(page, -1)
	if r.StatusCode != http.StatusOK || len(scripts) != 1 || strings.Contains(page, "<script ") || strings.Contains(page, "<iframe") {
		t.Fatalf("the second origin serves the shader page with its one inline script and no frame: %d %d\n%s", r.StatusCode, len(scripts), page)
	}
	sum := sha256.Sum256([]byte(scripts[0][1]))
	want := "default-src 'none'; script-src 'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'; base-uri 'none'; form-action 'none'; frame-ancestors " + e.Here
	if csp != want || strings.Contains(csp, "connect-src") {
		t.Fatalf("the shader page loads and reaches nothing and runs only its script:\n%q\nwant\n%q", csp, want)
	}
	if !strings.Contains(page, `const host = "`+e.Here+`"`) {
		t.Fatalf("the shader frame talks only to the client's origin: %s", page)
	}
	if r, body := get(e.URL, "/shader.html"); r.StatusCode != http.StatusNotFound || strings.Contains(body, "u_accent") {
		t.Fatalf("the main origin refuses the shader page: %d", r.StatusCode)
	}
}

// TestAFrameWithoutTheSecondOriginSaysWhichFrame: a deck with no second origin refuses a custom block's frame and a
// shader's, each in its own words. spec: SCR-008, OPS-019
func TestAFrameWithoutTheSecondOriginSaysWhichFrame(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithConfig(func(c *app.Config) {
		var mains []auth.Origin
		for _, o := range c.Origins.List() {
			mains = append(mains, auth.Origin{Main: o.Main})
		}
		c.Origins = auth.NewOrigins(mains...)
	}))
	noFollow := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for path, says := range map[string]string{"/custom": "deck: custom blocks need the second port", "/shader": "deck: shaders need the second port"} {
		u, _ := url.Parse(e.URL + path)
		req, _ := http.NewRequest(http.MethodGet, "http://127.0.0.1:"+u.Port()+path, nil)
		req.Host = "deck.localhost:" + u.Port()
		r, err := noFollow.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(r.Body)
		r.Body.Close()
		if r.StatusCode != http.StatusNotFound || strings.TrimSpace(string(b)) != says {
			t.Fatalf("%s without the second origin: %d %q, want %q", path, r.StatusCode, b, says)
		}
	}
}
