package harness

import (
	"os"
	"path/filepath"

	"deck2/internal/app"
	deckhome "deck2/internal/home"
)

// KeyFile is the key of secrets of every deck of the tests, outside each DECK_HOME; Main makes it and names it by
// DECK_SECRETS_KEY_FILE, so a deck binary a test starts reads it too.
var KeyFile string

func makeKey() (func(), error) {
	dir, err := os.MkdirTemp("", "deck-key-")
	if err != nil {
		return nil, err
	}
	KeyFile = filepath.Join(dir, "secrets.key")
	if err := deckhome.WriteFile(KeyFile, []byte(app.NewSecretsKey())); err != nil {
		os.RemoveAll(dir)
		return nil, err
	}
	if err := os.Setenv("DECK_SECRETS_KEY_FILE", KeyFile); err != nil {
		os.RemoveAll(dir)
		return nil, err
	}
	return func() { os.RemoveAll(dir) }, nil
}
