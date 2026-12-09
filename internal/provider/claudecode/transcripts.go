package claudecode

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"deck2/internal/home"
)

// Transcript is what the CLI keeps of a session in the home of a project: the file of the session and the folder
// beside it, by their names under Dir, the home of the login.
type Transcript struct {
	Session string
	Dir     string
	Names   []string
}

// Transcripts are the transcripts the CLI keeps in the homes of project, of every login; a link on the way is
// skipped, as the box writes the home. spec: OPS-018
func Transcripts(h home.Layout, project int64) []Transcript {
	var out []Transcript
	logins, _ := os.ReadDir(filepath.Dir(h.Agents(cli)))
	for _, l := range logins {
		if !l.IsDir() || l.Name() != cli && !strings.HasPrefix(l.Name(), cli+".") {
			continue
		}
		dir := h.Agent(l.Name(), project)
		root, err := os.OpenRoot(dir)
		if err != nil {
			continue
		}
		out = append(out, transcriptsIn(root, dir)...)
		_ = root.Close()
	}
	return out
}

// transcriptsIn lists the sessions under projects/<folder> of the home root, a folder for each the CLI worked in.
func transcriptsIn(root *os.Root, dir string) []Transcript {
	var out []Transcript
	if home.Plain(root, "projects") != nil {
		return nil
	}
	places, _ := fs.ReadDir(root.FS(), "projects")
	for _, p := range places {
		at := path.Join("projects", p.Name())
		if !p.IsDir() || home.Plain(root, at) != nil {
			continue
		}
		files, _ := fs.ReadDir(root.FS(), at)
		for _, f := range files {
			session, ok := strings.CutSuffix(f.Name(), ".jsonl")
			if !ok || !f.Type().IsRegular() {
				continue
			}
			t := Transcript{Session: session, Dir: dir, Names: []string{path.Join(at, f.Name())}}
			if fi, err := root.Lstat(path.Join(at, session)); err == nil && fi.IsDir() {
				t.Names = append(t.Names, path.Join(at, session))
			}
			out = append(out, t)
		}
	}
	return out
}
