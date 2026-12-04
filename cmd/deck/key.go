package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"deck2/internal/app"
	deckhome "deck2/internal/home"
)

// keyFile is the file of the key of secrets: DECK_SECRETS_KEY_FILE, else ~/.config/deck/secrets.key.
// spec: DATA-011
func keyFile() (string, error) {
	if p := os.Getenv("DECK_SECRETS_KEY_FILE"); p != "" {
		return p, nil
	}
	u, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(u, ".config", "deck", "secrets.key"), nil
}

// key makes a new key of secrets at the path given, else at keyFile; a key already there stays.
func key(args []string) error {
	if len(args) > 1 {
		return errors.New("deck key [path]: makes the key of secrets at path, else at DECK_SECRETS_KEY_FILE or ~/.config/deck/secrets.key")
	}
	path, err := keyFile()
	if err != nil {
		return err
	}
	if len(args) == 1 {
		path = args[0]
	}
	if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("%s is there already; a new key would lose the secrets the old one sealed", path)
	}
	dir, err := homeDir()
	if err != nil {
		return err
	}
	if err := deckhome.WriteFile(path, []byte(app.NewSecretsKey())); err != nil {
		return err
	}
	if _, err := app.SecretsKey(path, string(dir)); err != nil {
		os.Remove(path)
		return err
	}
	fmt.Printf("the key of secrets is %s; keep a copy apart from deck's folder: a lost key loses the secrets\n", path)
	return nil
}
