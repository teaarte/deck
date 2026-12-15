package browser

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"testing"

	"deck2/tests/harness"
)

// TestRealBrowserEveryFullViewHasBack: a document, a picture and a folder opened deeper from Files each have a back
// button, and it leads back to where the owner came from; a path of another screen has none (SCR-014).
func TestRealBrowserEveryFullViewHasBack(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t)
	e.Project("web", harness.DocsManifest)
	var d struct{ ID int64 }
	e.Must("deck.document_save", map[string]any{"project": "web", "name": "criteria.md", "kind": "doc", "text": "# Criteria"}, &d)
	var pic bytes.Buffer
	_ = png.Encode(&pic, image.NewRGBA(image.Rect(0, 0, 3, 2)))
	e.Upload("web", "dot.png", "image/png", pic.String())

	b := Open(t)
	b.call("browser_resize", map[string]any{"width": 1400, "height": 900})
	const visible = `[...document.querySelectorAll('[data-place]')].filter((x) => x.offsetParent)`
	place := func(what, js string) {
		b.until(what, visible+`.some((x) => `+js+`)`)
		b.eval(`(` + visible + `.find((x) => ` + js + `).click(), '')`)
	}
	back := `document.querySelector('[data-toolbar] [data-back]')`

	b.Open(e, "#/deck/files")
	b.until("the folders of the modules", visible+`.some((x) => x.innerText.toLowerCase().includes('web'))`)
	if got := b.eval(`String(!!` + back + `)`); got != "false" {
		t.Fatalf("the top of Files has no way back: %s", got)
	}
	place("the folder of web", `x.innerText.toLowerCase().includes('web')`)
	b.until("a folder opened deeper has its way back", `location.hash.includes('path=') && `+back+`?.offsetParent`)
	b.eval(`(` + back + `.click(), '')`)
	b.until("back at the top of Files", `!location.hash.includes('path=') && !`+back)

	place("the folder of web again", `x.innerText.toLowerCase().includes('web')`)
	place("its documents", `x.innerText.startsWith('Documents')`)
	place("the document", `x.innerText.includes('criteria.md')`)
	b.until("the document in full view with its way back", `location.hash === '#/p/web/document/`+fmt.Sprint(d.ID)+`' && `+back+`?.offsetParent`)
	b.eval(`(` + back + `.click(), '')`)
	b.until("back in the folder of documents", `location.hash.startsWith('#/deck/files?path=') && `+visible+`.some((x) => x.innerText.includes('criteria.md'))`)
	b.eval(`(` + back + `.click(), '')`)
	b.until("one step up, in the folder of web", visible+`.some((x) => x.innerText.startsWith('Data folder'))`)

	place("its files", `x.innerText.startsWith('Files')`)
	tile := `[...document.querySelectorAll('[data-tile]')].find((x) => x.offsetParent && x.innerText.includes('dot.png'))`
	b.until("the picture", tile)
	at := b.eval(`location.hash`)
	b.eval(`(` + tile + `.click(), '')`)
	b.until("the picture in full view with its way back", `document.querySelector('[data-lightbox] [data-back]')?.offsetParent`)
	b.shot("picture-back")
	b.eval(`(document.querySelector('[data-lightbox] [data-back]').click(), '')`)
	b.until("back in the folder of files", `!document.querySelector('[data-lightbox] [data-back]') && location.hash === `+fmt.Sprintf("%q", at)+` && `+tile)

	arrows := `[...document.querySelectorAll('[data-back], [data-module-back]')].filter((x) => x.offsetParent)`
	b.Open(e, "#/p/web/settings?tab=Files")
	b.until("a module's files with only its arrow to the desktop", `(() => { const a = `+arrows+`; return a.length === 1 && a[0].matches('[data-module-back]') })()`)
	place("the module's documents", `x.innerText.startsWith('Documents')`)
	b.until("a module's folder opened deeper has one way back, up", `(() => { const a = `+arrows+`; return location.hash.includes('path=') && a.length === 1 && a[0].matches('[data-toolbar] [data-back]') })()`)
	b.eval(`(` + back + `.click(), '')`)
	b.until("back at the top of the module's files", `!location.hash.includes('path=') && document.querySelector('[data-module-back]')?.offsetParent && !`+back)

	// A path of another tab is no folder of Files: the folder's dialog of Settings keeps the module's arrow.
	b.Open(e, "#/p/web/settings?tab=Access&dialog=edit-folder&folder=repo&location=%2Ftmp%2Frepo&path=documents")
	b.until("the dialog of a folder by its address", `document.querySelector('[data-dialog="edit-folder"]')`)
	if got := b.eval(`String(!!` + back + ` + '/' + !!document.querySelector('[data-module-back]'))`); got != `"false/true"` && got != "false/true" {
		t.Fatalf("a param path outside Files has no way up and keeps the module's arrow: %s", got)
	}
}
