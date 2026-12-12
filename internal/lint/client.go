package lint

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

var (
	// callers are the files of the client that call commands themselves: the live read, the screen and its press, the
	// run a press started; every other part reads through them or presses a button of the server.
	callers = []string{"web/src/lib/live.ts", "web/src/screen/useScreen.ts", "web/src/screen/act.ts", "web/src/ui/actions/pressStore.ts"}
	// commandCall is an import or re-export of call or invoke from the api, named over any lines, or of the whole api.
	commandCall = regexp.MustCompile(`\b(?:import|export)\s+(?:\{[^}]*\b(?:call|invoke)\b[^}]*\}|\*(?:\s+as\s+\w+)?)\s*from\s*['"](?:[^'"]*/)?api(?:\.ts)?['"]`)
	// commandName is an object that names a command by a literal: a button the client made itself.
	commandName = regexp.MustCompile("['\"]?\\bcommand['\"]?\\s*:\\s*['\"`]")
	// pressPath are the files that press a button of the server: the press, its act, the buttons, and the bridge of a
	// custom block, whose app names the command it calls.
	pressPath = []string{"web/src/screen/press.ts", "web/src/screen/act.ts", "web/src/ui/actions/", "web/src/blocks/custom/useAppBridge.ts"}
	// commandPick is a comparison of a button's command: the client choosing what a button of the server means.
	commandPick = regexp.MustCompile(`\.command\b\s*[!=]==?|[!=]==?\s*[\w.?]*\.command\b`)
	// relabel is a button spread with a label of the client's own after it.
	relabel = regexp.MustCompile(`\{\s*\.\.\.\s*(?:[\w.]*\.)?(?:act|action|button)s?\b[^{}]*?\blabel\s*:|\bact\s*=\s*\{\s*\{\s*\.\.\.[^{}]*?\blabel\s*:`)
	// formats is a date or number written by the client itself: format.ts is the one place of them.
	formats  = regexp.MustCompile(`\.toLocale(?:Date|Time)?String\(|\bnew\s+Intl\.|\bIntl\.\w+\([^)]*\)\s*\.format`)
	locales  = regexp.MustCompile(`from\s*'[./]*locales/`)
	keyWords = regexp.MustCompile(`\bt\(\s*['"][a-z_]+\.[a-z_]+['"]`)
)

// Client finds in the client a command called or named outside the parts that call, a label over a server's button, its
// own words or formats beside deck's dictionary and format.ts, and a key of words that is not the English text.
func Client(root string) ([]Violation, error) {
	return ClientOf(root, exceptions["label"], exceptions["pick"])
}

// ClientOf is Client by other exceptions of labels and of picks, for the check of the check.
func ClientOf(root string, labels, picked []string) ([]Violation, error) {
	var out []Violation
	var relabels, picks []place
	files := map[string][]span{}
	err := filepath.WalkDir(filepath.Join(root, "web", "src"), func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
		if !strings.HasSuffix(rel, ".ts") && !strings.HasSuffix(rel, ".tsx") {
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		files[rel] = nil
		text := string(b)
		line := func(at int) int { return 1 + strings.Count(text[:at], "\n") }
		find := func(re *regexp.Regexp, why string) {
			for _, m := range re.FindAllStringIndex(text, -1) {
				out = append(out, Violation{rel, line(m[0]), why})
			}
		}
		if !slices.ContainsFunc(pressPath, func(p string) bool { return strings.HasPrefix(rel, p) }) {
			for _, m := range commandPick.FindAllStringIndex(text, -1) {
				picks = append(picks, place{file: rel, line: line(m[0]), text: "a button picked by its command: the server names it by its role"})
			}
		}
		if !slices.Contains(callers, rel) {
			find(commandCall, "a command called outside the live read, the screen and the press: read it live or press a button of the server")
			find(commandName, "a command named by the client: its button comes from the server with the block's data")
		}
		if rel != "web/src/lib/format.ts" {
			find(formats, "a date or number formatted outside lib/format.ts: format it by a function there")
		}
		find(locales, "words of the client's own: deck's are in internal/words")
		find(keyWords, "a key of words that is not its English text")
		for _, m := range relabel.FindAllStringIndex(text, -1) {
			relabels = append(relabels, place{file: rel, line: line(m[0]), text: "a label over a button of the server: its label comes from the server"})
		}
		return nil
	})
	out = append(out, outside("label", relabels, labels, files)...)
	out = append(out, outside("pick", picks, picked, files)...)
	slices.SortStableFunc(out, func(a, b Violation) int {
		if c := strings.Compare(a.File, b.File); c != 0 {
			return c
		}
		return a.Line - b.Line
	})
	return out, err
}
