// Package shots draws a screen of deck in deck's own browser for the master to look at: a picture as a file of
// the calling process and how long the screen took to draw.
package shots

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"deck2/internal/fault"
	"deck2/internal/files"
	"deck2/internal/health"
	"deck2/internal/home"
	"deck2/internal/mcphost"
	"deck2/internal/registry"
	"deck2/internal/sandbox"
	"deck2/internal/store"
	"deck2/internal/tools"
	"deck2/internal/untrusted"
)

// Service is the browser deck opens its own pages in; its Owners lend it a token of the caller's rights for a while.
type Service struct {
	St     *store.Store
	Host   *mcphost.Host
	Argv   []string
	Home   home.Layout
	Base   string
	Owners Lender
	Themed func(ctx context.Context, workspace int64, name string) bool

	mu sync.Mutex
}

// Key names the browser of the shots on a device and its health row; it has no profile and reaches only deck.
func Key(device string) string { return "screen-shot-" + device }

func (s *Service) dir(name string) string { return filepath.Join(s.Home.Browser(), "shot", name) }

func (s *Service) spec(device string) mcphost.Spec {
	script := tools.NoWebRTC(s.Home)
	args := append(slices.Clone(s.Argv[1:]), "--headless", "--isolated", "--block-service-workers", "--output-dir", s.dir("out"),
		"--init-script", script, "--config", filepath.Join(s.dir("home"), "config.json"))
	if device == "phone" {
		args = append(args, "--device", "iPhone 15")
	} else {
		args = append(args, "--viewport-size", "1280x820")
	}
	// The browser of shots opens only deck's own pages, at deck's address on this machine.
	return mcphost.Spec{OwnHealth: true, Box: sandbox.Box{Kind: sandbox.KindBrowser, Mark: s.Host.Sandbox.Mark(sandbox.KindBrowser, Key(device)),
		Argv: append([]string{s.Argv[0]}, args...), Dir: s.dir("work"), Home: s.dir("home"), Read: []string{script}, Write: []string{s.dir("out")}, HostNet: true,
		Files: map[string]string{"config.json": tools.BrowserConfig(false)}}}
}

// check draws a blank page in the browser of a device and keeps how it went as its health row: ok once a picture is
// written, else the one line of its cause with the browser's log under it. spec: SCR-029, DSCR-025
func (s *Service) check(ctx context.Context, key string, spec mcphost.Spec) error {
	_, err := s.Host.Tools(ctx, key, spec)
	if err != nil {
		err = fault.Wrap("deck: the browser of the shots", err)
	}
	if err == nil {
		_, err = s.call(ctx, key, spec, "browser_navigate", map[string]any{"url": "about:blank"})
	}
	if err == nil {
		var pic *mcp.CallToolResult
		if pic, err = s.call(ctx, key, spec, "browser_take_screenshot", map[string]any{"type": "png"}); err == nil {
			_, err = s.picture(pic)
		}
	}
	status, note := health.OK, ""
	if err != nil {
		line, log := brief(err.Error())
		status, note, err = health.Error, health.WithDetails(line, log), fault.New(fault.Of(err).Type, line)
	}
	if werr := health.Write(ctx, s.St, health.Of{}, key, status, note); werr != nil && err == nil {
		err = werr
	}
	return err
}

// brief is a failure of the browser as one line, what failed and the cause its log names, and that log.
func brief(msg string) (line, log string) {
	head, log, ok := strings.Cut(msg, "; stderr: ")
	if !ok {
		head, log, _ = strings.Cut(strings.TrimSpace(msg), "\n")
	}
	cause := ""
	for _, l := range strings.Split(log, "\n") {
		l = strings.TrimSpace(l)
		if i := strings.Index(l, ":FATAL:"); i >= 0 {
			if j := strings.Index(l[i:], "] "); j >= 0 {
				l = l[i+j+2:]
			}
			cause = l
			break
		}
		if l != "" {
			cause = l
		}
	}
	if cause != "" && !strings.Contains(head, cause) {
		head = strings.TrimSuffix(strings.TrimSpace(head), ".") + ": " + cause
	}
	return untrusted.Flat(head, 400), strings.TrimSpace(log)
}

type screenCaptureIn struct {
	Address string `desc:"The address of the screen in deck's client, such as #/p/notes/main?tab=Ideas or #/deck/settings?dialog=connections; #/ is the tiles"`
	Scheme  string `enum:"light|dark" opt:"" desc:"The scheme; the device's own when left out"`
	Theme   string `opt:"" desc:"A theme to wear for the shot, as a preview; the theme in use when left out"`
	Device  string `enum:"computer|phone" opt:"" desc:"A computer's window, 1280×820, or a phone; a computer when left out"`
}

// ready is true in the page once its screen is drawn: no block waits for data, fonts and pictures are in, or the
// screen failed; its value is the ms since the page began to load.
const ready = `() => {
  if (document.querySelector('[data-screen-error]')) return performance.now();
  if (!document.querySelector('[data-screen-view]:not([aria-busy]) [data-screen], [data-apps]')) return 0;
  if (document.querySelector('[data-awaits], [data-pending]') || document.fonts.status !== 'loaded') return 0;
  if ([...document.images].some((i) => !i.complete && i.loading !== 'lazy')) return 0;
  return performance.now();
}`

var address = regexp.MustCompile(`^#/[^\s]*$`)

// shot opens the address under the caller's rights, waits for the screen to be drawn and keeps its picture.
func (s *Service) shot(ctx context.Context, act registry.Actor, in screenCaptureIn) (any, error) {
	if !address.MatchString(in.Address) {
		return nil, registry.Invalid("the address of a screen begins with #/, such as #/deck/settings")
	}
	if in.Theme != "" && s.Themed != nil && !s.Themed(ctx, act.Workspace, in.Theme) {
		return nil, registry.NotFound("no theme %q", in.Theme)
	}
	if len(s.Argv) == 0 {
		return nil, registry.Refuse("deck runs without a browser; set browser in its config")
	}
	device := in.Device
	if device == "" {
		device = "computer"
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	key, spec := Key(device), s.spec(device)
	// The browser starts and draws a blank page before the token is lent, so a slow first start does not outlast it.
	if err := s.check(ctx, key, spec); err != nil {
		return nil, err
	}
	// A page of deck that fails after the blank one drew turns the row of the browser to an error too. spec: SCR-029
	failed := func(err error) error {
		line, log := brief(err.Error())
		_ = health.Write(context.WithoutCancel(ctx), s.St, health.Of{}, key, health.Error, health.WithDetails(line, log))
		return err
	}
	token := s.Owners.Lend(act, 2*time.Minute)
	defer s.Owners.Return(token)
	// The page leaves on every way out, so it hears no more of the workspace once its token is back.
	defer func() {
		_, _ = s.call(context.WithoutCancel(ctx), key, spec, "browser_navigate", map[string]any{"url": "about:blank"})
	}()
	q := url.Values{"shot": {"1"}}
	if in.Theme != "" {
		q.Set("theme", in.Theme)
	}
	if in.Scheme != "" {
		q.Set("scheme", in.Scheme)
	}
	base := strings.TrimRight(s.Base, "/")
	// The browser sends the token in the header of every request of the page; a phone's full-page picture leaves the
	// frames of custom blocks blank, so its window grows to the page instead.
	page := base + "/?" + q.Encode() + "#" + strings.TrimPrefix(in.Address, "#")
	code := fmt.Sprintf(`async (page) => {
  await page.setExtraHTTPHeaders({ Authorization: %q });
  await page.goto(%q);
  const drawn = await page.waitForFunction(%s, null, { timeout: 30000, polling: 100 });
  const ms = await drawn.jsonValue();
  await page.waitForTimeout(250);
  await page.waitForFunction(%s, null, { timeout: 10000, polling: 100 });
  const window = page.viewportSize();
  const tall = %t ? Math.min(await page.evaluate(() => document.documentElement.scrollHeight), 8000) : 0;
  if (tall > window.height) {
    await page.setViewportSize({ width: window.width, height: tall });
    try {
      await page.waitForTimeout(250);
      await page.waitForFunction(%s, null, { timeout: 10000, polling: 100 });
    } catch (e) {
      await page.setViewportSize(window);
      throw e;
    }
  }
  const error = await page.evaluate(() => document.querySelector('[data-screen-error]')?.innerText ?? '');
  return JSON.stringify({ ms: Math.round(ms), error, window, grown: tall > window.height });
}`, "Bearer "+token, page, ready, ready, device == "phone", ready)
	res, err := s.call(ctx, key, spec, "browser_run_code_unsafe", map[string]any{"code": code})
	if err != nil {
		return nil, failed(err)
	}
	var drawn struct {
		MS     int64           `json:"ms"`
		Error  string          `json:"error"`
		Window json.RawMessage `json:"window"`
		Grown  bool            `json:"grown"`
	}
	if err := json.Unmarshal([]byte(result(res)), &drawn); err != nil {
		return nil, failed(fault.New(fault.DeckInternal, fmt.Sprintf("deck: the screen did not draw: %s", strings.TrimSpace(text(res)))))
	}
	pic, err := s.call(ctx, key, spec, "browser_take_screenshot", map[string]any{"type": "png", "fullPage": true})
	if drawn.Grown {
		_, _ = s.call(ctx, key, spec, "browser_run_code_unsafe", map[string]any{"code": fmt.Sprintf("async (page) => { await page.setViewportSize(%s); }", drawn.Window)})
	}
	if err != nil {
		return nil, failed(err)
	}
	png, err := s.picture(pic)
	if err != nil {
		return nil, failed(err)
	}
	out := map[string]any{"ms": drawn.MS, "type": "image/png", "size": len(png)}
	if drawn.Error != "" {
		out["error"] = drawn.Error
	}
	if act.ProcessID == 0 {
		out["kept"] = false
		return out, nil
	}
	name, _, err := files.Save(s.Home, act.ProcessID, "screen", "image/png", bytes.NewReader(png), 1<<28)
	if err != nil {
		return nil, err
	}
	out["file"], out["path"] = "results/"+name, filepath.Join(s.Home.Results(act.ProcessID), name)
	return out, nil
}

func (s *Service) call(ctx context.Context, key string, spec mcphost.Spec, tool string, args map[string]any) (*mcp.CallToolResult, error) {
	raw, _ := json.Marshal(args)
	res, err := s.Host.Call(ctx, key, spec, tool, raw, nil)
	if err != nil {
		return nil, fault.Wrap("deck: the browser of the shots", err)
	}
	if res.IsError {
		return nil, fault.New(fault.DeckInternal, "deck: the browser of the shots: "+strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(text(res)), "### Error")))
	}
	return res, nil
}

// picture is the PNG a screenshot answered with, or the file it saved in its folder.
func (s *Service) picture(res *mcp.CallToolResult) ([]byte, error) {
	for _, c := range res.Content {
		if img, ok := c.(*mcp.ImageContent); ok && len(img.Data) > 0 {
			return img.Data, nil
		}
	}
	if m := saved.FindStringSubmatch(text(res)); m != nil {
		path := m[1]
		if !filepath.IsAbs(path) {
			path = filepath.Join(s.dir("out"), path)
		}
		if rel, err := filepath.Rel(s.dir("out"), path); err == nil && filepath.IsLocal(rel) {
			return home.ReadIn(s.dir("out"), rel, maxPicture)
		}
	}
	return nil, fault.New(fault.DeckInternal, "deck: the browser of the shots gave no picture")
}

// maxPicture is the largest screenshot deck reads from the folder of the browser.
const maxPicture = 32 << 20

var saved = regexp.MustCompile(`([^\s()\[\]]+\.png)`)

func text(res *mcp.CallToolResult) string {
	var b strings.Builder
	for _, c := range res.Content {
		if t, ok := c.(*mcp.TextContent); ok {
			b.WriteString(t.Text + "\n")
		}
	}
	return b.String()
}

// result is what a run of code returned: the JSON after "### Result", unquoted once when Playwright quoted it.
func result(res *mcp.CallToolResult) string {
	t := text(res)
	if _, after, ok := strings.Cut(t, "### Result"); ok {
		t = after
	}
	t = strings.TrimSpace(t)
	if i := strings.Index(t, "\n###"); i >= 0 {
		t = strings.TrimSpace(t[:i])
	}
	var inner string
	if json.Unmarshal([]byte(t), &inner) == nil {
		return inner
	}
	return t
}

// Commands are the shot of a screen.
func (s *Service) Commands() []*registry.Command {
	return []*registry.Command{registry.Def("screen_capture", "Screen shot",
		"Draws a screen of deck's client in deck's own browser under the caller's rights, as a computer or a phone, light or dark, in a theme to try; answers the picture as a file of the calling process (file, and path to read it) and ms, how long the screen took to draw, with error when it failed.",
		registry.OwnerSide, s.shot).Brings(registry.FromData).Stays()}
}

// Lender lends a token of an actor's rights for a while.
type Lender interface {
	// Lend gives a token of the actor's rights for d.
	Lend(act registry.Actor, d time.Duration) string
	// Return ends a token Lend gave.
	Return(token string)
}
