package auth

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"deck2/internal/home"
	"deck2/internal/nonce"
)

// Times and tries of a code that pairs a device.
const (
	CodeLife  = 10 * time.Minute
	codeTries = 5
)

// code is a file of the folder of codes: the sha256 of the code, until when it pairs, what device it pairs and how
// many ceremonies it began; an asked one (link.go) also holds its browser's secret and the owner's approval.
type code struct {
	Hash      string    `json:"hash"`
	Until     time.Time `json:"until"`
	Kind      string    `json:"kind"`
	Name      string    `json:"name"`
	Workspace int64     `json:"workspace"`
	Tries     int       `json:"tries"`
	// Secret is the sha256 of the secret the cookie of the browser that asked the code holds; Asked when it asked.
	Secret string    `json:"secret,omitempty"`
	Asked  time.Time `json:"asked,omitzero"`
	// From is the address the browser asked from.
	From string `json:"from,omitempty"`
	// Approved is when the owner approved an asked code, Touched when they touched the passkey for it.
	Approved time.Time `json:"approved,omitzero"`
	Touched  time.Time `json:"touched,omitzero"`
	file     string
}

// Code makes a code that pairs one device of kind in the workspace for ten minutes.
func (a *Auth) Code(workspace int64, kind, name string) (string, time.Time, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return WriteCode(a.cfg.Home, a.st.Now(), workspace, kind, name)
}

// WriteCode writes a code into the folder of codes of a home, as deck pair does while deck runs or not; workspace 0
// is deck's first one.
func WriteCode(h home.Layout, now time.Time, workspace int64, kind, name string) (string, time.Time, error) {
	switch kind {
	case Browser, Node:
	default:
		return "", time.Time{}, errors.New("deck: a device is a browser or a node")
	}
	raw, until := nonce.Token(), now.Add(CodeLife)
	c := code{Hash: hash(raw), Until: until, Kind: kind, Name: name, Workspace: workspace}
	if err := os.MkdirAll(h.Pair(), 0o700); err != nil {
		return "", time.Time{}, err
	}
	b, _ := json.Marshal(c)
	return raw, until, home.WriteFile(filepath.Join(h.Pair(), nonce.Hex(8)), b)
}

// take finds the code of raw that pairs a device and counts a try of it; a code past its time, or past its tries for a
// new try, is gone. It runs under a.mu.
func (a *Auth) take(raw string, try bool) (code, error) { return a.find(raw, false, try) }

// find is take of a code asked by a browser, or of one that pairs; it runs under a.mu.
func (a *Auth) find(raw string, asked, try bool) (code, error) {
	entries, err := os.ReadDir(a.cfg.Home.Pair())
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return code{}, err
	}
	want, now := hash(raw), a.st.Now()
	for _, e := range entries {
		path := filepath.Join(a.cfg.Home.Pair(), e.Name())
		b, err := os.ReadFile(path)
		var c code
		if err != nil || json.Unmarshal(b, &c) != nil || now.After(c.Until) || try && c.Tries >= codeTries {
			_ = os.Remove(path)
			continue
		}
		if subtle.ConstantTimeCompare([]byte(c.Hash), []byte(want)) != 1 || (c.Secret != "") != asked {
			continue
		}
		c.file = path
		if try {
			c.Tries++
			b, _ := json.Marshal(c)
			if err := home.WriteFile(path, b); err != nil {
				return code{}, err
			}
		}
		return c, nil
	}
	return code{}, ErrSignIn
}

// spend ends a code once its device is paired; a second use finds nothing.
func (a *Auth) spend(c code) error {
	if err := os.Remove(c.file); err != nil {
		return ErrSignIn
	}
	return nil
}
