package claudecode

import (
	"os"
	"path/filepath"
	"strings"

	"deck2/internal/home"
)

// Transcript is what the CLI keeps of a session in the home of a project: the file of the session and the folder
// beside it, by Dir and their names in it.
type Transcript struct {
	Session string
	Dir     string
	Names   []string
}

// Transcripts are the transcripts the CLI keeps in the homes of project, of every login. spec: OPS-018
func Transcripts(h home.Layout, project int64) []Transcript {
	var out []Transcript
	logins, _ := os.ReadDir(filepath.Dir(h.Agents(cli)))
	for _, l := range logins {
		if !l.IsDir() || l.Name() != cli && !strings.HasPrefix(l.Name(), cli+".") {
			continue
		}
		// The CLI keeps a folder of its sessions for each folder it worked in.
		places, _ := os.ReadDir(filepath.Join(h.Agent(l.Name(), project), "projects"))
		for _, p := range places {
			dir := filepath.Join(h.Agent(l.Name(), project), "projects", p.Name())
			files, _ := os.ReadDir(dir)
			for _, f := range files {
				session, ok := strings.CutSuffix(f.Name(), ".jsonl")
				if !ok || !f.Type().IsRegular() || !p.IsDir() {
					continue
				}
				t := Transcript{Session: session, Dir: dir, Names: []string{f.Name()}}
				if fi, err := os.Lstat(filepath.Join(dir, session)); err == nil && fi.IsDir() {
					t.Names = append(t.Names, session)
				}
				out = append(out, t)
			}
		}
	}
	return out
}
