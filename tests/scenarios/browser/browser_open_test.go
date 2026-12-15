package browser

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"deck2/internal/app"
	"deck2/internal/auth"
	"deck2/tests/harness"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// checkBuiltClient builds web/dist when a source of it is newer, once for the package.
func checkBuiltClient(t *testing.T) {
	t.Helper()
	harness.BuildClient(t)
}

type playwright struct {
	t    *testing.T
	sess *mcp.ClientSession
	dir  string
	kind string
	// base is the address of deck the page signed in at: deck.localhost by the cookie of the owner's browser, or an
	// address a test paired the browser at with a passkey.
	base string
	// paired says the virtual authenticator of the browser holds a passkey of deck.
	paired bool
}

// Open starts the browser of a test on deck's client, after it builds web/dist when that is older than web.
func Open(t *testing.T, kind ...string) *playwright {
	t.Helper()
	checkBuiltClient(t)
	return newPlaywright(t, kind...)
}

// newPlaywright starts Playwright MCP headless, its screenshots in DECK_SCREENSHOTS when that is set.
func newPlaywright(t *testing.T, browser ...string) *playwright {
	t.Helper()
	// Each test keeps its pictures in a folder of its own, as tests run side by side.
	out := t.TempDir()
	if dir := os.Getenv("DECK_SCREENSHOTS"); dir != "" {
		out = filepath.Join(dir, strings.ReplaceAll(t.Name(), "/", "-"))
		if err := os.MkdirAll(out, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	args := append(slices.Clone(app.DefaultBrowser[1:]), "--headless", "--isolated", "--caps=vision", "--ignore-https-errors", "--output-dir", out)
	kind := "chrome"
	if len(browser) > 0 {
		kind = browser[0]
		args = append(args, "--browser", kind)
	} else {
		// Chromium registers a service worker only from an origin whose certificate it takes, which the TLS of the test
		// is not.
		config := filepath.Join(t.TempDir(), "playwright.json")
		if err := os.WriteFile(config, []byte(`{"browser": {"launchOptions": {"args": ["--ignore-certificate-errors"]}}}`), 0o600); err != nil {
			t.Fatal(err)
		}
		args = append(args, "--config", config)
	}
	cmd := exec.Command(app.DefaultBrowser[0], args...)
	cmd.SysProcAttr, cmd.Dir = &syscall.SysProcAttr{Setpgid: true}, out
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	sess, err := mcp.NewClient(&mcp.Implementation{Name: "deck-test", Version: "0"}, nil).Connect(ctx, &mcp.CommandTransport{Command: cmd, TerminateDuration: 2 * time.Second}, nil)
	if err != nil {
		t.Fatalf("Playwright MCP starts: %v", err)
	}
	// The browser goes before the servers of the test, whole and in bounded time, so no page keeps a connection open.
	t.Cleanup(func() {
		closed := make(chan struct{})
		go func() {
			_ = sess.Close()
			close(closed)
		}()
		select {
		case <-closed:
		case <-time.After(10 * time.Second):
			t.Log("Playwright MCP did not close in 10 s; killed")
		}
		if cmd.Process != nil {
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		}
	})
	return &playwright{t: t, sess: sess, dir: out, kind: kind}
}

func (b *playwright) call(tool string, args map[string]any) string {
	b.t.Helper()
	text, failed := b.try(tool, args)
	if failed {
		b.t.Fatalf("%s: %s", tool, text)
	}
	return text
}

// try calls a tool of the browser and says whether it failed, such as an evaluation a navigation cut short.
func (b *playwright) try(tool string, args map[string]any) (string, bool) {
	b.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	res, err := b.sess.CallTool(ctx, &mcp.CallToolParams{Name: tool, Arguments: args})
	if err != nil {
		b.t.Fatalf("%s: %v", tool, err)
	}
	var text strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			text.WriteString(tc.Text)
		}
	}
	return text.String(), res.IsError
}

func (b *playwright) open(u string) { b.call("browser_navigate", map[string]any{"url": u}) }

// eval runs a function in the page and returns its result, which must be a string.
func (b *playwright) eval(js string) string {
	b.t.Helper()
	out := b.call("browser_evaluate", map[string]any{"function": "() => { const W = document.querySelector('[data-block]') ?? document; return " + js + " }"})
	_, after, ok := strings.Cut(out, "### Result")
	if !ok {
		b.t.Fatalf("evaluate gave no result: %s", out)
	}
	line := strings.TrimSpace(after)
	if i := strings.Index(line, "\n"); i >= 0 {
		line = line[:i]
	}
	var s string
	if json.Unmarshal([]byte(line), &s) != nil {
		return line
	}
	return s
}

// look puts a part of the look on from the tab Look of Settings, opening the tab when it is not open: a theme by the
// button Wear of its item in the dialog Themes, any other part by the picker of its row; it waits until the page wears it.
func (b *playwright) look(name, value string) {
	b.t.Helper()
	worn := lookWorn(name, value)
	at := `page.locator('[data-table] tr', { hasText: '` + lookTitles[name] + `' }).locator('[data-pick]')`
	pick := `await at.click(); await page.locator('[role=option][value="` + value + `"]:visible').click();`
	if name == "theme" {
		worn = `document.documentElement.dataset.deckTheme === '` + value + `'`
		if b.eval(`String(`+worn+`)`) == "true" {
			return
		}
		item := `[...document.querySelectorAll('[data-item]')].find((x) => x.offsetParent && x.innerText.split('\n')[0].trim().toLowerCase() === '` + value + `')`
		if b.eval(`String(!!`+item+`)`) != "true" {
			b.eval(`(location.hash = '#/deck/settings?tab=Look&dialog=themes', '')`)
		}
		b.until("the theme "+value+" listed", item)
		// On a phone the item's Wear waits in its menu.
		inline := b.eval(`String(!!(`+item+`).querySelector('[data-verb="wear"]')?.offsetParent)`) == "true"
		b.eval(`(() => { const x = ` + item + `; (x.querySelector('[data-verb="wear"]')?.offsetParent ? x.querySelector('[data-verb="wear"]') : x.querySelector('[data-more]')).click(); return '' })()`)
		if !inline {
			menu := `[...document.querySelectorAll('[data-more-menu] [data-verb="wear"]')].find((x) => x.offsetParent)`
			b.until("the menu of the theme", menu)
			b.eval(`(` + menu + `.click(), '')`)
		}
		b.until(name+" "+value, worn)
		b.eval(`(document.querySelector('[data-dialog="themes"] .mantine-Modal-close')?.click(), '')`)
		b.until("the themes closed", `!document.querySelector('[data-dialog="themes"] .mantine-Modal-content')`)
		return
	}
	if b.eval(`String(`+worn+`)`) == "true" {
		return
	}
	b.call("browser_run_code_unsafe", map[string]any{"code": `async (page) => { const at = ` + at + `;
		if (!(await at.isVisible())) { await page.evaluate(() => { location.hash = '#/deck/settings?tab=Look' }); await at.waitFor(); }
		` + pick + ` }`})
	b.until(name+" "+value, worn)
}

// unfold opens the folded block of this title and waits until it is open.
func (b *playwright) unfold(title string) {
	b.t.Helper()
	fold := `[...document.querySelectorAll('[data-fold]')].find((x) => x.offsetParent && x.innerText.trim().startsWith('` + title + `'))`
	b.until("the fold "+title, fold)
	b.eval(`(() => { const x = ` + fold + `; if (x.dataset.fold === 'closed') x.click(); return '' })()`)
	b.until("the fold "+title+" open", fold+`?.dataset.fold === 'open'`)
}

// lookWorn is true once the page wears a part of the look and keeps it in its cache.
func lookWorn(name, value string) string {
	want := `'` + value + `'`
	if name == "mascot" || name == "motion" {
		want = fmt.Sprint(value == "on")
	}
	return `JSON.parse(localStorage.getItem('deck-look') ?? '{}').` + name + ` === ` + want
}

// keepLook puts a part of the look on this browser's device by deck.look_set, as the Look's table does, and waits until
// the open page wears it.
func (b *playwright) keepLook(e *harness.Env, name, value string) {
	b.t.Helper()
	e.Must("deck.look_set", map[string]any{"name": name, "value": value}, nil)
	b.until(name+" "+value+" kept", lookWorn(name, value))
}

// lookShown is the table of the look drawn on the tab Look.
const lookShown = `document.querySelector('[data-table] [data-pick]')`

// lookPick is the picker of the row of a part of the look.
func lookPick(name string) string {
	return `[...document.querySelectorAll('[data-table] tr')].find((r) => r.innerText.includes('` + lookTitles[name] + `'))?.querySelector('[data-pick]')`
}

// lookTitles are the titles of the rows of the look's table by the part each picks.
var lookTitles = map[string]string{"language": "Language of the interface", "scheme": "Color scheme", "accent": "Accent",
	"density": "Density", "font": "Font size", "mascot": "Mascot", "motion": "Animations"}

// pageWait is how long the page has to show what a test waits for; a page shows it in seconds.
const pageWait = 30 * time.Second

func (b *playwright) until(what, cond string) {
	b.t.Helper()
	done := false
	defer func() {
		if !done {
			b.shot("failed")
			b.t.Logf("no %s in the page:\n%s", what, b.eval("document.body.innerText"))
		}
	}()
	harness.UntilWithin(b.t, pageWait, what+" in the page", func() bool {
		out, failed := b.try("browser_evaluate", map[string]any{"function": "() => { const W = document.querySelector('[data-block]') ?? document; return String(!!(" + cond + ")) }"})
		if failed && !strings.Contains(out, "Execution context was destroyed") {
			done = true
			b.t.Fatalf("browser_evaluate: %s", out)
		}
		_, after, _ := strings.Cut(out, "### Result")
		done = !failed && strings.HasPrefix(strings.TrimSpace(after), `"true"`)
		return done
	})
}

func (b *playwright) shot(name string) {
	b.call("browser_take_screenshot", map[string]any{"filename": fmt.Sprintf("web-%s.png", name), "fullPage": true})
}

// pressIn clicks the button of a verb in a row or an item, also in its more menu, or the item that opens by it.
func pressIn(scope, verb string) string {
	return `(() => { const s = ` + scope + `; let b = s.querySelector('[data-verb="` + verb + `"]');
		const m = !b && s.querySelector('[data-more]');
		if (m) { m.click(); b = document.querySelector('[data-more-menu="' + m.dataset.more + '"] [data-verb="` + verb + `"]'); }
		if (!b) b = s;
		b.click(); return '' })()`
}

// reviewAndEnable presses the line of a draft in Settings, which opens the page of what it may do, then Enable there.
func (b *playwright) reviewAndEnable(name string) {
	b.eval(pressIn(itemOf(name, ""), "review"))
	b.until("the page of what "+name+" may do", `location.hash.startsWith('#/deck/draft') && document.querySelector('[data-verb="enable"]')`)
	b.eval(`(document.querySelector('[data-verb="enable"]').click(), '')`)
}

// itemOf finds a list item by its title and a part of its text; a card's letter placeholder is not its title.
func itemOf(title, part string) string {
	return `[...document.querySelectorAll('[data-item]')].find((x) => [...x.children].filter((c) => !c.matches('[data-letter]')).map((c) => c.innerText).join('\n').trim().split('\n')[0].trim() === '` + title + `' && x.innerText.includes('` + part + `'))`
}

// Open opens deck of e as its owner with rest, more of the query then the route, at deck.localhost, signed in by the
// cookie of the owner's browser there.
func (b *playwright) Open(e *harness.Env, rest string) {
	b.t.Helper()
	if b.base != e.Here {
		b.OpenVia(e.Here, e, rest)
		return
	}
	b.open(b.base + "/?owner=1" + rest)
}

// OpenVia is Open at base, a server before deck at deck.localhost or an address that leads there; the page loads
// anew, as an address that differs from the one before only after # would not load it.
func (b *playwright) OpenVia(base string, e *harness.Env, rest string) {
	b.t.Helper()
	var cookies []string
	for _, at := range []string{e.Here, base} {
		u, _ := url.Parse(at)
		cookies = append(cookies, fmt.Sprintf(`{ name: %q, value: %q, url: 'http://%s:%s', httpOnly: true, sameSite: 'Strict' }`,
			harness.HereCookieName("http://"+auth.HereName+":"+u.Port()), e.HereCookie, auth.HereName, u.Port()))
	}
	b.call("browser_run_code_unsafe", map[string]any{"code": `async (page) => { await page.context().addCookies([` + strings.Join(cookies, ", ") + `]); }`})
	b.base = base
	query, route, _ := strings.Cut(rest, "#")
	b.open("about:blank")
	b.open(base + "/?owner=1" + query + "#" + route)
}

// press clicks a button once the call has settled, so the tool does not wait out the stream of events the press
// opens: it waits for each request the call starts within half a second.
func (b *playwright) press(sel string) {
	b.eval(`(setTimeout(() => document.querySelector('` + sel + `').click(), 700), '')`)
}

// signIn signs the browser in at base and opens rest: it pairs by a link of deck with a new passkey the first time,
// as the owner's phone does, and signs in with that passkey after.
func (b *playwright) signIn(e *harness.Env, base, rest string) {
	b.t.Helper()
	if !b.paired {
		var link struct{ Code string }
		e.Must("deck.pair_link", map[string]any{"name": "the test's browser"}, &link)
		query, route, _ := strings.Cut(rest, "#")
		// A page reads the code of a link as it loads, not on a change of its fragment.
		b.open("about:blank")
		b.open(base + "/?owner=1" + query + "#pair=" + link.Code + route)
		b.until("the page that pairs this browser", `document.querySelector('[data-signin="pair"]:not([disabled])')`)
		b.press(`[data-signin="pair"]`)
		b.paired = true
	} else {
		b.open(base + "/?owner=1" + rest)
		b.until("the page that signs in", `document.querySelector('[data-signin="passkey"]')`)
		b.press(`[data-signin="passkey"]`)
	}
	b.until("the client signed in", `!document.querySelector('[data-signin-page]') && document.querySelector('#root > *')`)
	b.base = base
}

// passkeyJS is an authenticator in the page for WebKit, which Playwright gives no virtual one.
//
//go:embed testdata/passkey.js
var passkeyJS string

// authenticator gives the browser a passkey authenticator that answers at once: Chromium's virtual one, kept on the
// page, in WebKit one in the pages it opens next.
func (b *playwright) authenticator() {
	b.t.Helper()
	if b.kind == "webkit" {
		js, _ := json.Marshal(passkeyJS)
		b.call("browser_run_code_unsafe", map[string]any{"code": `async (page) => { await page.context().addInitScript(` + string(js) + `); }`})
		return
	}
	b.call("browser_run_code_unsafe", map[string]any{"code": `async (page) => {
  page.deckAuthn = await page.context().newCDPSession(page);
  await page.deckAuthn.send('WebAuthn.enable');
  const { authenticatorId } = await page.deckAuthn.send('WebAuthn.addVirtualAuthenticator', { options: { protocol: 'ctap2',
    transport: 'internal', hasResidentKey: true, hasUserVerification: true, isUserVerified: true, automaticPresenceSimulation: true } });
  page.deckAuthnId = authenticatorId;
}`})
}

// file puts a file into a file input as picking it does.
func (b *playwright) file(el, name, content string) {
	b.t.Helper()
	b.eval(fmt.Sprintf(`(() => { const i = %s; const dt = new DataTransfer(); dt.items.add(new File([%q], %q, { type: 'text/plain' }));
		i.files = dt.files; i.dispatchEvent(new Event('change', { bubbles: true })); return '' })()`, el, content, name))
}

// pick opens a select and clicks the option with the label in the list of that select.
func (b *playwright) pick(sel, label string) {
	b.t.Helper()
	// A filter is chips: its chip of the label is pressed.
	chip := fmt.Sprintf(`[...document.querySelectorAll(%q + ' label')].find((x) => x.innerText.trim() === %q)`, sel, label)
	if b.eval(fmt.Sprintf(`String(!!document.querySelector(%q)?.querySelector('input[type=radio]'))`, sel)) == "true" {
		b.until("the chip "+label, chip)
		b.eval(fmt.Sprintf(`(%s.click(), '')`, chip))
		return
	}
	b.eval(fmt.Sprintf(`(document.querySelector(%q).click(), '')`, sel))
	opt := fmt.Sprintf(`(() => { const id = document.querySelector(%q).getAttribute('aria-controls'); const box = id && document.getElementById(id);
		return [...(box || document).querySelectorAll('[role=option]')].find((o) => o.innerText.trim() === %q) })()`, sel, label)
	b.until("the option "+label, opt)
	b.eval(fmt.Sprintf(`(%s.click(), '')`, opt))
}

// unfold is a wait that opens the folded block of this title until it stands open.
func unfold(title string) string {
	return `(() => { const f = [...document.querySelectorAll('[data-fold]')].find((x) => x.innerText.includes(` + "'" + title + "'" + `));
		if (f?.dataset.fold === 'closed') f.click(); return f?.dataset.fold === 'open' })()`
}
