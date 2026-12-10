package lint

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// tokensFile is the one file of the client that reads the motion tokens of the theme.
const tokensFile = "web/src/motion/tokens.ts"

var (
	cssTime  = regexp.MustCompile(`(?:^|[^\w.#-])\d*\.?\d+m?s\b`)
	easing   = regexp.MustCompile(`\b(?:cubic-bezier|linear)\(`)
	jsTime   = regexp.MustCompile(`\b\d+(?:\.\d+)?ms\b|['"` + "`" + `]\d*\.?\d+s['"` + "`" + `]|[dD]uration:\s*[1-9]`)
	jsEasing = regexp.MustCompile(`\bcubic-bezier\(`)
)

// Motion finds in web/src a duration or an easing of its own, outside the theme's motion tokens: a CSS time or a
// cubic-bezier/linear() of CSS, and a time in ms, a duration's number or a cubic-bezier of a script. spec: QUA-018
func Motion(root string) ([]Violation, error) {
	var out []Violation
	src := filepath.Join(root, "web", "src")
	err := filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
		css := strings.HasSuffix(rel, ".css")
		js := (strings.HasSuffix(rel, ".ts") || strings.HasSuffix(rel, ".tsx")) && !strings.HasSuffix(rel, ".gen.ts")
		if (!css && !js) || rel == tokensFile {
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for i, line := range strings.Split(string(b), "\n") {
			if css && cssTime.MatchString(line) || js && jsTime.MatchString(line) {
				out = append(out, Violation{rel, i + 1, "a duration of its own, not the theme's motion token"})
			}
			if css && easing.MatchString(line) || js && jsEasing.MatchString(line) {
				out = append(out, Violation{rel, i + 1, "an easing of its own, not the theme's motion token"})
			}
		}
		return nil
	})
	return out, err
}
