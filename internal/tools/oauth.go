package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"sync"
	"time"

	"golang.org/x/oauth2"

	"deck2/internal/egress"
	"deck2/internal/fault"
	"deck2/internal/manifest"
	"deck2/internal/nonce"
	"deck2/internal/registry"
	"deck2/internal/store"
	"deck2/internal/store/db"
)

// ErrSignIn is an access that ran out or was revoked: only the owner's sign-in brings it back; of a login tool, the
// owner's secrets it sends.
type ErrSignIn struct{ Why, Login string }

func (e *ErrSignIn) Error() string {
	if e.Login != "" {
		return "deck: the service refused the sign-in of the login tool " + e.Login + "; the owner checks the secrets it sends: " + e.Why
	}
	return "deck: the service needs the owner to sign in again (deck.oauth_start): " + e.Why
}

// OAuth keeps oauth2 tokens as secrets of the module of the tool: a sign-in by PKCE with a callback on localhost,
// then refreshes at the token URL by the module's policy, written only while the secret is what deck read.
type OAuth struct {
	Secrets func(workspace int64, project, name string) (string, error)
	// Swap writes a secret only while it still holds old; false when it changed meanwhile.
	Swap func(workspace int64, project, name, old, value string) (bool, error)

	mu    sync.Mutex
	locks map[string]*sync.Mutex
}

func (o *OAuth) config(p db.Project, a manifest.Auth, redirect string) (*oauth2.Config, error) {
	id, err := o.Secrets(p.WorkspaceID, p.Name, a.ClientID)
	if err != nil {
		return nil, err
	}
	secret, err := o.Secrets(p.WorkspaceID, p.Name, a.ClientSecret)
	if err != nil {
		return nil, err
	}
	return &oauth2.Config{ClientID: id, ClientSecret: secret, Scopes: a.Scopes, RedirectURL: redirect,
		Endpoint: oauth2.Endpoint{AuthURL: a.AuthURL, TokenURL: a.TokenURL}}, nil
}

func (o *OAuth) lock(p db.Project, name string) *sync.Mutex {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.locks == nil {
		o.locks = map[string]*sync.Mutex{}
	}
	k := fmt.Sprint(p.WorkspaceID, "/", p.Name, "/", name)
	if o.locks[k] == nil {
		o.locks[k] = &sync.Mutex{}
	}
	return o.locks[k]
}

// Access is a valid access token, refreshed first when it ran out or when force says the service refused it.
func (o *OAuth) Access(ctx context.Context, p db.Project, reach egress.Policy, a manifest.Auth, force bool) (string, error) {
	l := o.lock(p, a.Token)
	l.Lock()
	defer l.Unlock()
	raw, err := o.Secrets(p.WorkspaceID, p.Name, a.Token)
	if err != nil {
		return "", &ErrSignIn{Why: "no token yet"}
	}
	var tok oauth2.Token
	if err := json.Unmarshal([]byte(raw), &tok); err != nil || tok.AccessToken == "" {
		return "", &ErrSignIn{Why: "the stored token does not parse"}
	}
	if !force && (tok.Expiry.IsZero() || tok.Expiry.Sub(store.Wall()) > time.Minute) {
		return tok.AccessToken, nil
	}
	if tok.RefreshToken == "" {
		return "", &ErrSignIn{Why: "the token ran out and has no refresh token"}
	}
	conf, err := o.config(p, a, "")
	if err != nil {
		return "", err
	}
	old := tok
	old.Expiry = store.Wall().Add(-time.Hour)
	next, err := conf.TokenSource(context.WithValue(ctx, oauth2.HTTPClient, tokenClient(conf, reach)), &old).Token()
	if err != nil {
		var re *oauth2.RetrieveError
		if errors.As(err, &re) && re.Response != nil && re.Response.StatusCode < 500 {
			return "", &ErrSignIn{Why: re.Error()}
		}
		return "", fault.New(fault.Network, fmt.Sprintf("deck: refreshing the token: %v", err))
	}
	b, _ := json.Marshal(next)
	ok, err := o.Swap(p.WorkspaceID, p.Name, a.Token, raw, string(b))
	if err != nil {
		return "", err
	}
	if !ok {
		now, err := o.Secrets(p.WorkspaceID, p.Name, a.Token)
		if err == nil && json.Unmarshal([]byte(now), &tok) == nil && tok.AccessToken != "" {
			return tok.AccessToken, nil
		}
	}
	return next.AccessToken, nil
}

// Start begins a sign-in: a one-time state, a PKCE verifier and a callback listener on localhost that
// live for FlowTTL. done runs with the outcome once the service called back or the flow ran out.
func (o *OAuth) Start(ctx context.Context, p db.Project, reach egress.Policy, a manifest.Auth, done func(error)) (string, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	redirect := "http://" + ln.Addr().String() + "/callback"
	conf, err := o.config(p, a, redirect)
	if err != nil {
		_ = ln.Close()
		return "", err
	}
	state, verifier := nonce.Hex(16), oauth2.GenerateVerifier()
	var once sync.Once
	srv := &http.Server{ReadHeaderTimeout: 10 * time.Second}
	finish := func(err error) {
		once.Do(func() {
			go func() {
				c, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				_ = srv.Shutdown(c)
			}()
			done(err)
		})
	}
	used := false
	var mu sync.Mutex
	srv.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		mu.Lock()
		first := !used && r.URL.Path == "/callback" && q.Get("state") == state
		used = used || first
		mu.Unlock()
		if !first {
			http.Error(w, "deck: this sign-in link was already used or is not deck's", http.StatusBadRequest)
			return
		}
		err := o.exchange(r.Context(), p, reach, a, conf, q.Get("code"), q.Get("error"), verifier)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
		} else {
			_, _ = w.Write([]byte("Signed in; deck has the access now. You can close this window."))
		}
		finish(err)
	})
	go func() { _ = srv.Serve(ln) }()
	const ttl = 10 * time.Minute
	time.AfterFunc(ttl, func() { finish(registry.Invalid("the sign-in was not finished within %s", ttl)) })
	return conf.AuthCodeURL(state, oauth2.S256ChallengeOption(verifier)), nil
}

func (o *OAuth) exchange(ctx context.Context, p db.Project, reach egress.Policy, a manifest.Auth, conf *oauth2.Config, code, refused, verifier string) error {
	if refused != "" || code == "" {
		return fault.New(fault.RightsDenied, "deck: the service did not grant access: "+refused)
	}
	tok, err := conf.Exchange(context.WithValue(ctx, oauth2.HTTPClient, tokenClient(conf, reach)), code, oauth2.VerifierOption(verifier))
	if err != nil {
		return fault.New(fault.Network, fmt.Sprintf("deck: getting the token: %v", err))
	}
	b, _ := json.Marshal(tok)
	l := o.lock(p, a.Token)
	l.Lock()
	defer l.Unlock()
	old, _ := o.Secrets(p.WorkspaceID, p.Name, a.Token)
	_, err = o.Swap(p.WorkspaceID, p.Name, a.Token, old, string(b))
	return err
}

// tokenClient is the client of the token URL of conf: its host when public, and the policy of the module.
func tokenClient(conf *oauth2.Config, reach egress.Policy) *http.Client {
	return egress.Client(egress.With(reach, conf.Endpoint.TokenURL), time.Minute)
}
