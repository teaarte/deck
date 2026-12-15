package browser

import (
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"deck2/tests/harness"
)

// TestRealBrowserAWallpaperUploadsByThePicker: Upload a wallpaper opens the browser's file picker, with no form, and
// the picked picture becomes the backdrop of the theme in use for the scheme the device shows. spec: SCR-028, DSCR-024
func TestRealBrowserAWallpaperUploadsByThePicker(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t, harness.WithAgent(harness.Idle))
	b := Open(t)
	path := filepath.Join(b.dir, "wall.png")
	if err := os.WriteFile(path, []byte(harness.Solid(color.RGBA{30, 40, 60, 255})), 0o600); err != nil {
		t.Fatal(err)
	}
	b.call("browser_resize", map[string]any{"width": 1440, "height": 900})
	b.call("browser_run_code_unsafe", map[string]any{"code": `async (page) => { await page.emulateMedia({ colorScheme: 'dark' }); }`})
	b.Open(e, "#/deck/settings?tab=Look")
	b.until("the device in its dark scheme", `document.documentElement.getAttribute('data-mantine-color-scheme') === 'dark'`)
	upload := `[...document.querySelectorAll('[data-block] button')].find((x) => x.offsetParent && x.innerText.trim() === 'Upload a wallpaper')`
	b.until("the button of the upload", upload)
	b.call("browser_run_code_unsafe", map[string]any{"code": `async (page) => { await page.getByRole('button', { name: 'Upload a wallpaper', exact: true }).click(); }`})
	b.call("browser_file_upload", map[string]any{"paths": []string{path}})
	var l struct {
		Name   string
		Images map[string]struct{ Light, Dark string }
	}
	e.Until("the picture the backdrop of the dark scheme", func() bool {
		e.Must("deck.theme_get", nil, &l)
		return strings.HasPrefix(l.Images["backdrop"].Dark, "/api/files/")
	})
	if got := b.eval(`String(document.querySelectorAll('[role=dialog]').length)`); got != "0" {
		t.Fatalf("the upload opens no dialog: %s", got)
	}
	b.shot("wallpaper-uploaded")
}
