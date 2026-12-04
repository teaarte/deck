package secrets

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"deck2/internal/home"
)

// sealed starts a sealed file: the format, then the id of its key on the same line.
const sealed = "deck-sealed 1 "

// Key seals the secrets and the keys of connections at rest by AES-256-GCM.
// spec: DATA-011, DDATA-012
type Key struct {
	aead cipher.AEAD
	id   string
	file string
}

// NewKey is a new key of secrets: 32 random bytes in base64, one line.
func NewKey() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return base64.StdEncoding.EncodeToString(b) + "\n"
}

// KeyAt is the key of secrets in the file at path, which lies outside the folder of deck at dir.
func KeyAt(path, dir string) (*Key, error) {
	how := fmt.Sprintf("make one with: deck key %s (or: umask 077; head -c 32 /dev/urandom | base64 > %s), and keep a copy apart from deck's folder; a lost key loses the secrets", path, path)
	if path == "" {
		return nil, errors.New("no key of secrets: DECK_SECRETS_KEY_FILE names its file")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	if d, err := filepath.Abs(dir); err == nil && (home.Within(d, abs) || home.Within(home.Real(d), home.Real(abs))) {
		return nil, fmt.Errorf("the key of secrets %s lies inside deck's folder %s, where a snapshot would carry it; move it out and name it by DECK_SECRETS_KEY_FILE", path, dir)
	}
	fi, err := os.Stat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, fmt.Errorf("no key of secrets at %s; %s", path, how)
	case err != nil:
		return nil, fmt.Errorf("the key of secrets at %s does not read: %w", path, err)
	case fi.IsDir():
		return nil, fmt.Errorf("the key of secrets at %s is a folder, as Docker makes one when the key beside compose.yaml is missing; remove the folder and %s", path, how)
	}
	b, err := home.ReadIn(filepath.Dir(abs), filepath.Base(abs), 4096)
	if err != nil {
		return nil, fmt.Errorf("the key of secrets at %s does not read: %w", path, err)
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(b)))
	if err != nil || len(raw) != 32 {
		return nil, fmt.Errorf("the key of secrets at %s is not 32 bytes in base64; %s", path, how)
	}
	block, err := aes.NewCipher(raw)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(raw)
	return &Key{aead: aead, id: hex.EncodeToString(sum[:4]), file: abs}, nil
}

// File is the path of the key's file, which no box shows.
func (k *Key) File() string {
	if k == nil {
		return ""
	}
	return k.file
}

// seal is value sealed: the line of the format and the key's id, then the nonce and the sealed bytes.
func (k *Key) seal(value []byte) ([]byte, error) {
	if k == nil {
		return nil, errors.New("deck has no key of secrets")
	}
	nonce := make([]byte, k.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	out := append([]byte(sealed+k.id+"\n"), nonce...)
	return k.aead.Seal(out, nonce, value, nil), nil
}

// open is the value of a file as stored; a file a deck before sealing left is plain and read as it is.
func (k *Key) open(b []byte) ([]byte, error) {
	if !bytes.HasPrefix(b, []byte(sealed)) {
		return b, nil
	}
	if k == nil {
		return nil, errors.New("deck has no key of secrets")
	}
	id, rest, ok := bytes.Cut(b[len(sealed):], []byte("\n"))
	if !ok || string(id) != k.id {
		return nil, fmt.Errorf("a secret is sealed by the key %s, not by deck's key %s", id, k.id)
	}
	n := k.aead.NonceSize()
	if len(rest) < n {
		return nil, errors.New("a sealed secret is cut short")
	}
	return k.aead.Open(nil, rest[:n], rest[n:], nil)
}
