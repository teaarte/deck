package lint

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

const (
	// tokensFile is the one file of the client that reads the motion tokens of the theme.
	tokensFile = "web/src/motion/tokens.ts"
	// motionDir holds the one animator and the one keyframe set; keyframesFile is that set.
	motionDir     = "web/src/motion/"
	keyframesFile = "web/src/motion/motion.css"
)

// paced are the files outside motionDir that read the tokens: the look paces Mantine's own parts by them.
var paced = []string{"web/src/theme/look.ts"}

var (
	cssTime  = regexp.MustCompile(`(?:^|[^\w.#-])\d*\.?\d+m?s\b`)
	easing   = regexp.MustCompile(`\b(?:cubic-bezier|linear)\(`)
	jsTime   = regexp.MustCompile(`\b\d+(?:\.\d+)?ms\b|['"` + "`" + `]\d*\.?\d+s['"` + "`" + `]|[dD]uration:\s*[1-9]`)
	jsEasing = regexp.MustCompile(`\bcubic-bezier\(`)
	animates = regexp.MustCompile(`\.animate\(`)
	tokens   = regexp.MustCompile(`from\s*['"][./]*motion/tokens['"]`)
	frames   = regexp.MustCompile(`@keyframes\b`)
)

// Motion finds in web/src a duration or an easing outside the theme's motion tokens, and an animation, a read of the
// tokens or a keyframe outside the one animator and keyframe set of web/src/motion. spec: QUA-018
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
		mover := strings.HasPrefix(rel, motionDir)
		for i, line := range strings.Split(string(b), "\n") {
			if js && !mover && animates.MatchString(line) {
				out = append(out, Violation{rel, i + 1, "an animation of its own: move it by web/src/motion/animate.ts"})
			}
			if js && !mover && !slices.Contains(paced, rel) && tokens.MatchString(line) {
				out = append(out, Violation{rel, i + 1, "the motion tokens read outside the one animator, web/src/motion"})
			}
			if css && rel != keyframesFile && frames.MatchString(line) {
				out = append(out, Violation{rel, i + 1, "a keyframe of its own: name one of web/src/motion/motion.css"})
			}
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
