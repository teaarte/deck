package harness

import (
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"deck2/web"
)

// ClientDir is web/dist of this tree as deck serves it, built or not; tests read it at each request.
var ClientDir = filepath.Join(Root, "web", "dist")

// WithClient serves the client of dir instead of web/dist, the page of an unbuilt client when dir holds none.
func WithClient(dir string) Option {
	return func(s *setup) { s.client = dir }
}

// clientFS serves the client of a folder as it is at each request, so a build after deck started is served.
type clientFS string

func (d clientFS) Open(name string) (fs.File, error) { return web.Or(os.DirFS(string(d))).Open(name) }

// clientInputs are the files the client's build reads, beside web/ without its build and packages.
var clientInputs = []string{"web", "internal/words/ru.json", "schemas/catalog.json", "schemas/palette.json"}

// buildClient builds web/dist once for the package when a source of it is newer than its index.html or it has none.
var buildClient = sync.OnceValue(func() error {
	built, err := os.Stat(filepath.Join(ClientDir, "index.html"))
	if err == nil && !newerThan(built.ModTime()) {
		return nil
	}
	web := filepath.Join(Root, "web")
	if _, err := os.Stat(filepath.Join(web, "node_modules")); err != nil {
		if out, err := npm(web, "ci"); err != nil {
			return fmt.Errorf("npm ci in web: %v\n%s", err, out)
		}
	}
	if out, err := npm(web, "run", "build"); err != nil {
		return fmt.Errorf("the web client builds: %v\n%s", err, out)
	}
	return nil
})

// BuildClient builds web/dist when it is older than its sources, once for the test package.
func BuildClient(t *testing.T) {
	t.Helper()
	if err := buildClient(); err != nil {
		t.Fatal(err)
	}
}

func npm(dir string, args ...string) ([]byte, error) {
	cmd := exec.Command("npm", args...)
	cmd.Dir = dir
	return cmd.CombinedOutput()
}

// newerThan says a file of the client's inputs changed after at.
func newerThan(at time.Time) bool {
	newer := false
	for _, in := range clientInputs {
		_ = filepath.WalkDir(filepath.Join(Root, in), func(path string, d fs.DirEntry, err error) error {
			if err != nil || newer {
				return filepath.SkipAll
			}
			if d.IsDir() && (d.Name() == "node_modules" || path == ClientDir) {
				return filepath.SkipDir
			}
			if info, err := d.Info(); err == nil && !d.IsDir() && info.ModTime().After(at) {
				newer = true
			}
			return nil
		})
	}
	return newer
}
