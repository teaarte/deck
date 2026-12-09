package auth

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"deck2/internal/home"
	"deck2/internal/nonce"
	"deck2/internal/registry"
	"deck2/internal/store"
	"deck2/internal/store/db"
)

// A browser that cannot hold a passkey asks for a short code, which the owner approves on a device signed in.
// spec: DATA-017, DDATA-017

// letters are those of an asked code: no 0, O, 1 or I, which a TV's screen mixes up.
const letters = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

const (
	askedLen = 8
	// askedMost is how many asked codes wait at once; past it a browser asks later.
	askedMost = 50
)

// Asked is a code a browser asked: the code it shows, the address of deck with the code in its fragment for the
// owner's camera, its end, and the secret the browser's cookie keeps.
type Asked struct {
	Code   string    `json:"code"`
	Link   string    `json:"link"`
	Until  time.Time `json:"until"`
	Secret string    `json:"-"`
}

// ErrAsked refuses a code while too many asked ones wait.
var ErrAsked = registry.Limited("too many devices ask to sign in right now; ask again in a few minutes")

// Ask makes a code a browser of the origin signs in by once the owner approves it, bound to a secret of its own.
func (a *Auth) Ask(o Origin, br Client) (Asked, error) {
	if _, err := relying(o); err != nil {
		return Asked{}, err
	}
	b := make([]byte, askedLen)
	_, _ = rand.Read(b)
	for i := range b {
		b[i] = letters[int(b[i])%len(letters)]
	}
	raw, secret := string(b), nonce.Token()
	a.mu.Lock()
	defer a.mu.Unlock()
	entries, err := os.ReadDir(a.cfg.Home.Pair())
	if err != nil && !os.IsNotExist(err) {
		return Asked{}, err
	}
	if len(entries) >= askedMost {
		// The codes past their time go before the count.
		_, _ = a.find("", true, false)
		if entries, _ = os.ReadDir(a.cfg.Home.Pair()); len(entries) >= askedMost {
			return Asked{}, ErrAsked
		}
	}
	// A session keeps its start to the millisecond, so a touch in the millisecond of the ask counts as after it.
	now := a.st.Now().Truncate(time.Millisecond)
	c := code{Hash: hash(raw), Until: now.Add(CodeLife), Kind: Browser, Name: Named(br.Agent), Secret: hash(secret), Asked: now, From: br.Address}
	if err := os.MkdirAll(a.cfg.Home.Pair(), 0o700); err != nil {
		return Asked{}, err
	}
	j, _ := json.Marshal(c)
	if err := home.WriteFile(filepath.Join(a.cfg.Home.Pair(), nonce.Hex(8)), j); err != nil {
		return Asked{}, err
	}
	return Asked{Code: raw, Link: strings.TrimRight(o.Main, "/") + "/#/deck/settings?tab=Devices&dialog=approve&code=" + raw,
		Until: c.Until, Secret: secret}, nil
}

// asked is a code as the owner types it: its letters in capitals, without spaces or dashes.
func asked(raw string) string {
	return strings.ToUpper(strings.NewReplacer(" ", "", "-", "").Replace(strings.TrimSpace(raw)))
}

// Asker is the browser that asked a code: the name its User-Agent claims, the address it asked from and when.
type Asker struct {
	Name, From string
	At         time.Time
}

// Asking is the browser that asked a code waiting for the owner's approval.
func (a *Auth) Asking(raw string) (Asker, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	c, err := a.find(asked(raw), true, false)
	if err != nil || !c.Approved.IsZero() || c.Tries >= codeTries {
		return Asker{}, false
	}
	return Asker{Name: c.Name, From: c.From, At: c.Asked}, true
}

// Approve approves an asked code for a workspace by the owner's touch of a passkey at touched.
func (a *Auth) Approve(raw string, workspace int64, touched time.Time) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	c, err := a.find(asked(raw), true, false)
	if err != nil || !c.Approved.IsZero() || c.Tries >= codeTries {
		return errors.Join(err, ErrSignIn)
	}
	c.Approved, c.Touched, c.Workspace = a.st.Now(), touched, workspace
	b, _ := json.Marshal(c)
	return home.WriteFile(c.file, b)
}

// claimed is what a claim of an asked code comes to.
type claimed int

const (
	refused claimed = iota
	waits
	signsIn
)

// claim: an asked code c (nil once spent) signs in only before its end, under its tries, claimed by its own secret
// and approved by a passkey touched after the ask, within FreshKey before the approval.
func claim(c *code, secret string, now time.Time) claimed {
	if c == nil || c.Secret == "" || secret == "" || now.After(c.Until) || c.Tries >= codeTries ||
		subtle.ConstantTimeCompare([]byte(c.Secret), []byte(hash(secret))) != 1 {
		return refused
	}
	if c.Approved.IsZero() {
		return waits
	}
	if c.Approved.After(now) || c.Touched.Before(c.Asked) ||
		!registry.Touched(registry.Actor{Kind: registry.Owner, Passkey: c.Touched}, c.Approved) {
		return refused
	}
	return signsIn
}

// Claim signs in the browser that asked a code, by the secret of its cookie, once the owner approved it: a device of
// its own with no passkey. It says waiting while the owner has not; a claim by another secret counts a try.
func (a *Auth) Claim(ctx context.Context, raw, secret string, br Client) (Begun, bool, error) {
	a.mu.Lock()
	var c *code
	if found, err := a.find(asked(raw), true, false); err == nil {
		c = &found
	} else if !errors.Is(err, ErrSignIn) {
		a.mu.Unlock()
		return Begun{}, false, err
	}
	switch claim(c, secret, a.st.Now()) {
	case waits:
		a.mu.Unlock()
		return Begun{}, true, nil
	case refused:
		if c != nil {
			c.Tries++
			b, _ := json.Marshal(c)
			_ = home.WriteFile(c.file, b)
		}
		a.mu.Unlock()
		return Begun{}, false, ErrSignIn
	}
	err := a.spend(*c)
	a.mu.Unlock()
	if err != nil {
		return Begun{}, false, err
	}
	b, err := store.TxGet(a.st, ctx, func(ctx context.Context, q *db.Queries) (Begun, error) {
		space, err := workspace(ctx, q, c.Workspace)
		if err != nil {
			return Begun{}, err
		}
		b, err := a.signIn(ctx, q, space, 0, c.Name, br, true)
		if err != nil {
			return Begun{}, err
		}
		return b, a.told(ctx, q, space, fmt.Sprintf("A new device, %s, signed in to deck by a code you approved; it asked from %s. It holds no passkey; not yours? Revoke it in Settings, Devices.",
			c.Name, cmp.Or(c.From, "?")))
	})
	return b, false, err
}
