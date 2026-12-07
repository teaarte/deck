package api

import (
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"fmt"
	"io/fs"
	"net/http"
	"net/netip"
	"strings"
)

// sandboxPage is the outer frame of a custom block: the block's HTML goes to its inner frame.
//
//go:embed sandbox.html
var sandboxPage string

// sandboxCSP keeps a custom block off the network: scripts and styles inline or from the second origin, named, since
// WebKit does not take 'self' for the opaque origin of the block's frame.
const sandboxCSP = "default-src 'none'; script-src 'self' %s 'unsafe-inline'; style-src 'unsafe-inline'; img-src data: blob:; " +
	"font-src data:; media-src data: blob:; connect-src 'none'; form-action 'none'; base-uri 'none'; frame-ancestors %s"

// shaderPage is the frame of a skin's shader: deck's one script, which checks the shader and draws it on WebGL2.
//
//go:embed shader.html
var shaderPage string

// shaderCSP lets a shader's frame run its one script, by hash, and load or reach nothing.
const shaderCSP = "default-src 'none'; script-src 'sha256-%s'; base-uri 'none'; form-action 'none'; frame-ancestors %s"

// shaderFor is the shader page for the client's origin with the hash of its script.
func shaderFor(main string) (page, hash string) {
	page = strings.Replace(shaderPage, "{{HOST}}", main, 1)
	_, script, _ := strings.Cut(page, "<script>")
	script, _, _ = strings.Cut(script, "</script>")
	sum := sha256.Sum256([]byte(script))
	return page, base64.StdEncoding.EncodeToString(sum[:])
}

// Sandbox serves the second origin: the proxy page of custom blocks, the MCP Apps library for them and the frame of
// a skin's shader, nothing else. It reads no cookie and passes none on.
func (s *Server) Sandbox() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /sandbox.html", func(w http.ResponseWriter, r *http.Request) {
		o, ok := s.origins.OfSide(r.Host)
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Security-Policy", fmt.Sprintf(sandboxCSP, o.Side, o.Main))
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		fmt.Fprint(w, strings.Replace(sandboxPage, "{{HOST}}", o.Main, 1))
	})
	mux.HandleFunc("GET /shader.html", func(w http.ResponseWriter, r *http.Request) {
		o, ok := s.origins.OfSide(r.Host)
		if !ok {
			http.NotFound(w, r)
			return
		}
		page, hash := shaderFor(o.Main)
		w.Header().Set("Content-Security-Policy", fmt.Sprintf(shaderCSP, hash, o.Main))
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		fmt.Fprint(w, page)
	})
	mux.HandleFunc("GET /ext-apps.js", func(w http.ResponseWriter, r *http.Request) {
		b, err := fs.ReadFile(s.web, "ext-apps.js")
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/javascript")
		w.Header().Set("Access-Control-Allow-Origin", "*")
		_, _ = w.Write(b)
	})
	// The browser of deck's shots sends its token with every request, so a block's frame asks before it loads the
	// library.
	mux.HandleFunc("OPTIONS /ext-apps.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Headers", "authorization")
		w.WriteHeader(http.StatusNoContent)
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Del("Cookie")
		w.Header().Set("Referrer-Policy", "no-referrer")
		mux.ServeHTTP(w, r)
	})
}

// framesOnly keeps the frames of the client on its origins and blobs (a PDF in the viewer of the browser), its images
// and media on deck, and its scripts to deck's files (WebAssembly for the PDF worker), no inline or injected one.
func (s *Server) framesOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		src := "'self'"
		if o := originOf(r); o.Side != "" && named(o.RPID()) {
			src += " " + o.Side
		}
		w.Header().Set("Content-Security-Policy", "script-src 'self' 'wasm-unsafe-eval'; object-src 'none'; base-uri 'none'; "+
			"frame-src "+src+" blob:; img-src 'self' data: blob:; media-src 'self' data: blob:; frame-ancestors 'self'")
		next.ServeHTTP(w, r)
	})
}

// toSide sends a frame of the client, a custom block's or a shader's, to its page on the second origin of the origin
// the client came to.
func (s *Server) toSide(page string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		o := originOf(r)
		if o.Side == "" {
			refuse(w, r, "deck: custom blocks need the second port", http.StatusNotFound)
			return
		}
		if !named(o.RPID()) {
			refuse(w, r, "deck: custom blocks need an address a CSP names, such as localhost or an IPv4 one", http.StatusNotFound)
			return
		}
		http.Redirect(w, r, o.Side+page, http.StatusFound)
	}
}

// named says a CSP can name a host: a name or an IPv4 address, not an IPv6 one.
func named(host string) bool {
	ip, err := netip.ParseAddr(strings.Trim(host, "[]"))
	return err != nil || ip.Is4()
}
