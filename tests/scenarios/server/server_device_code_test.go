package server

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"deck2/tests/harness"
)

// tvAgent is the User-Agent of a TV's browser, which deck names "Android — Chrome".
const tvAgent = "Mozilla/5.0 (Linux; Android 12; BRAVIA 4K) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0 Safari/537.36"

// asking is a browser that cannot hold a passkey, such as a TV: it asks for a code and claims it by its cookie's secret.
type asking struct {
	e      *harness.Env
	secret string
	Code   string
	Link   string
	QR     string
}

// rite sends a step of signing in from the asking browser at deck's https address, with the secret it keeps.
func (a *asking) rite(t *testing.T, step string, body any) (int, string, *http.Response) {
	t.Helper()
	b, _ := json.Marshal(body)
	req := harness.At(a.e.URL, a.e.Https(), "POST", "/auth/"+step, strings.NewReader(string(b)))
	req.Header.Set("User-Agent", tvAgent)
	if a.secret != "" {
		req.AddCookie(&http.Cookie{Name: "__Host-deck-ask", Value: a.secret})
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	status, out, _, _ := harness.Answer(resp)
	return status, string(out), resp
}

// askCode asks deck for a code as a TV's browser does and gives the status of the ask.
func askCode(t *testing.T, e *harness.Env) (*asking, int) {
	t.Helper()
	a := &asking{e: e}
	status, out, resp := a.rite(t, "code/ask", map[string]any{})
	if status != 200 {
		return a, status
	}
	for _, c := range resp.Cookies() {
		if c.Name == "__Host-deck-ask" && c.HttpOnly && c.Secure && c.SameSite == http.SameSiteStrictMode {
			a.secret = c.Value
		}
	}
	if err := json.Unmarshal([]byte(out), a); err != nil || a.secret == "" {
		t.Fatalf("an ask gives a code and keeps its secret in a cookie only the browser holds: %s %v", out, err)
	}
	return a, status
}

// claim claims the code by the secret the browser keeps and gives the status, the body and the cookie of a session.
func (a *asking) claim(t *testing.T) (int, string, string) {
	t.Helper()
	status, out, resp := a.rite(t, "code/claim", map[string]any{"code": a.Code})
	cookie := ""
	for _, c := range resp.Cookies() {
		if c.Name == "__Host-deck" {
			cookie = c.Value
		}
	}
	return status, out, cookie
}

// touch is a session of the owner's phone whose passkey was touched just now.
func touch(t *testing.T, e *harness.Env, phone *harness.Passkey) harness.Client {
	t.Helper()
	cookie, err := phone.Login(e.URL, e.Https())
	if err != nil {
		t.Fatal(err)
	}
	return e.Signed(cookie)
}

// signedByCode signs a TV in by a code the owner's phone approves and gives the TV's cookie.
func signedByCode(t *testing.T, e *harness.Env, phone *harness.Passkey) string {
	t.Helper()
	tv, status := askCode(t, e)
	if status != 200 {
		t.Fatalf("a TV asks for a code: %d", status)
	}
	if code, out := touch(t, e, phone).Call("deck.device_approve", map[string]any{"code": tv.Code}); code != 200 {
		t.Fatalf("the owner approves the code with a fresh touch: %d %s", code, out)
	}
	status, out, cookie := tv.claim(t)
	if status != 200 || cookie == "" {
		t.Fatalf("the TV signs in once the code is approved: %d %s", status, out)
	}
	return cookie
}

// TestADeviceWithoutAPasskeySignsInByACodeTheOwnerApproves: a TV's code, approved with a fresh touch by the owner who
// sees which device asks, signs it in as a device with no passkey, which the owner revokes. spec: DATA-017, DDATA-017
func TestADeviceWithoutAPasskeySignsInByACodeTheOwnerApproves(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithClock())
	phone, _ := pairSecond(t, e, "phone")
	owner := touch(t, e, phone)
	e.Clock.Add(time.Second)
	tv, status := askCode(t, e)
	if status != 200 || !regexp.MustCompile(`^[A-HJ-NP-Z2-9]{8}$`).MatchString(tv.Code) ||
		tv.Link != e.Https()+"/#/deck/settings?tab=Devices&dialog=approve&code="+tv.Code || !strings.HasPrefix(tv.QR, "iVBORw0KGgo") {
		t.Fatalf("a TV gets a code of eight letters and the QR of deck's address with the code in its fragment: %d %+v", status, tv)
	}
	if status, out, cookie := tv.claim(t); status != 200 || !strings.Contains(out, `"waiting":true`) || cookie != "" {
		t.Fatalf("the code signs nothing in until the owner approves it: %d %s", status, out)
	}
	e.Clock.Add(3 * time.Minute)
	code, out := owner.Call("deck.device_approve", map[string]any{"code": tv.Code})
	if code != http.StatusPreconditionRequired || !regexp.MustCompile(`calls itself Android — Chrome, which asked from (127\.0\.0\.1|::1) 3 min ago`).Match(out) {
		t.Fatalf("a touch before the ask approves nothing; the owner sees the name the device claims, its address and when it asked: %d %s", code, out)
	}
	if code, out := touch(t, e, phone).Call("deck.device_approve", map[string]any{"code": strings.ToLower(tv.Code[:4]) + "-" + tv.Code[4:]}); code != 200 ||
		!strings.Contains(string(out), "Android — Chrome") {
		t.Fatalf("the owner approves the code as typed, with a fresh touch: %d %s", code, out)
	}
	status, out2, cookie := tv.claim(t)
	if status != 200 || cookie == "" {
		t.Fatalf("the TV signs in once the code is approved: %d %s", status, out2)
	}
	var ds []device
	e.Signed(cookie).Must("deck.devices_list", map[string]any{}, &ds)
	var mine *device
	for i := range ds {
		if ds[i].This {
			mine = &ds[i]
		}
	}
	if mine == nil || mine.Name != "Android — Chrome" || mine.Kind != "browser" || mine.Passkey != "" {
		t.Fatalf("the TV is a device of its own with no passkey: %+v", ds)
	}
	if got := notes(t, e, "by a code you approved; it asked from 127.0.0.1"); len(got) != 1 && len(notes(t, e, "it asked from ::1")) != 1 {
		t.Fatalf("the owner's feed tells of the device signed in by a code: %+v", got)
	}
	e.Must("deck.device_revoke", map[string]any{"device": mine.ID}, nil)
	if code, _ := e.Signed(cookie).Call("deck.menu_get", map[string]any{}); code != 401 {
		t.Fatalf("a revoked TV opens nothing: %d", code)
	}
}

// TestADeviceCodeIsRefusedExpiredReusedOrUnapproved: a code signs in only the browser that asked it, once, within its
// time and tries, after the owner approved it with a fresh touch; a code that pairs is not one of them. spec: DATA-017
func TestADeviceCodeIsRefusedExpiredReusedOrUnapproved(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithClock())
	phone, _ := pairSecond(t, e, "phone")
	tv, _ := askCode(t, e)
	other, _ := askCode(t, e)
	if status, _, _, _ := harness.Rite(e.URL, e.Https(), "pair/begin", map[string]any{"code": tv.Code}); status != 403 {
		t.Fatalf("an asked code pairs no passkey: %d", status)
	}
	if code, _ := touch(t, e, phone).Call("deck.device_approve", map[string]any{"code": "ABCDEFGH"}); code != 404 {
		t.Fatalf("a code no device asked approves nothing: %d", code)
	}
	stale := touch(t, e, phone)
	e.Clock.Add(5*time.Minute + time.Second)
	if code, out := stale.Call("deck.device_approve", map[string]any{"code": tv.Code}); code != http.StatusPreconditionRequired {
		t.Fatalf("an approval with a touch over five minutes old is refused: %d %s", code, out)
	}
	if status, out, cookie := tv.claim(t); status != 200 || !strings.Contains(out, `"waiting":true`) || cookie != "" {
		t.Fatalf("an unapproved code signs nothing in: %d %s", status, out)
	}
	if code, out := touch(t, e, phone).Call("deck.device_approve", map[string]any{"code": tv.Code}); code != 200 {
		t.Fatalf("the owner approves with a fresh touch: %d %s", code, out)
	}
	if code, _ := touch(t, e, phone).Call("deck.device_approve", map[string]any{"code": tv.Code}); code != 404 {
		t.Fatalf("a code is approved once: %d", code)
	}
	thief := &asking{e: e, secret: other.secret, Code: tv.Code}
	for i := range 5 {
		if status, _, cookie := thief.claim(t); status != 403 || cookie != "" {
			t.Fatalf("another browser's cookie claims nothing, try %d: %d", i+1, status)
		}
		if i == 0 {
			if status, out, _ := (&asking{e: e, Code: tv.Code}).claim(t); status != 403 {
				t.Fatalf("a claim with no cookie is refused: %d %s", status, out)
			}
		}
	}
	if status, out, _ := tv.claim(t); status != 403 {
		t.Fatalf("a code past its tries signs nothing in: %d %s", status, out)
	}

	if code, out := touch(t, e, phone).Call("deck.device_approve", map[string]any{"code": other.Code}); code != 200 {
		t.Fatalf("the owner approves the other code: %d %s", code, out)
	}
	if status, out, cookie := other.claim(t); status != 200 || cookie == "" {
		t.Fatalf("the browser that asked signs in by its own cookie: %d %s", status, out)
	}
	if status, _, cookie := other.claim(t); status != 403 || cookie != "" {
		t.Fatalf("a code is spent once: %d", status)
	}

	late, _ := askCode(t, e)
	if code, out := touch(t, e, phone).Call("deck.device_approve", map[string]any{"code": late.Code}); code != 200 {
		t.Fatalf("the owner approves a third code: %d %s", code, out)
	}
	e.Clock.Add(11 * time.Minute)
	if status, _, cookie := late.claim(t); status != 403 || cookie != "" {
		t.Fatalf("a code past ten minutes signs nothing in: %d", status)
	}
}

// TestDeviceCodesAreLimited: an address asks for five codes in ten minutes; the sixth ask is refused. spec: DATA-017
func TestDeviceCodesAreLimited(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	for i := range 5 {
		if _, status := askCode(t, e); status != 200 {
			t.Fatalf("ask %d is within the limit: %d", i+1, status)
		}
	}
	if _, status := askCode(t, e); status != http.StatusTooManyRequests {
		t.Fatalf("the sixth ask is refused: %d", status)
	}
}

// TestADeviceWithoutAPasskeyCannotMakeALongTrust: a device signed in by a code holds no passkey, so an answer that
// trusts for long is refused from it even right after it signed in. spec: DATA-017, GATE-001
func TestADeviceWithoutAPasskeyCannotMakeALongTrust(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	phone, _ := pairSecond(t, e, "phone")
	tv := e.Signed(signedByCode(t, e, phone))
	if code, out := tv.Call("deck.menu_get", map[string]any{}); code != 200 {
		t.Fatalf("the TV works as the owner's device: %d %s", code, out)
	}
	for _, c := range []struct {
		command string
		input   map[string]any
	}{
		{"deck.right_set", map[string]any{"project": "master", "right": "network", "subject": "*", "answer": "always"}},
		{"deck.pair_link", map[string]any{"name": "tablet"}},
		{"deck.token_create", map[string]any{"name": "more", "commands": []string{"deck.projects_list"}}},
	} {
		if code, out := tv.Call(c.command, c.input); code != http.StatusPreconditionRequired || !strings.Contains(string(out), "passkey") {
			t.Fatalf("%s from a device with no passkey is refused: %d %s", c.command, code, out)
		}
	}
	if code, out := touch(t, e, phone).Call("deck.right_set", map[string]any{"project": "master", "right": "network", "subject": "*", "answer": "always"}); code != 200 {
		t.Fatalf("the same answer goes from the phone with a fresh touch: %d %s", code, out)
	}
	// Nor can it lock the owner out: revoking a passkey or another device takes a fresh passkey. spec: DATA-017
	var ds []device
	tv.Must("deck.devices_list", map[string]any{}, &ds)
	var keys []struct{ ID int64 }
	tv.Must("deck.passkeys_list", map[string]any{}, &keys)
	if len(ds) < 2 || len(keys) == 0 {
		t.Fatalf("the owner has devices and passkeys: %+v %+v", ds, keys)
	}
	var mine int64
	for _, d := range ds {
		if d.This {
			mine = d.ID
			continue
		}
		if code, out := tv.Call("deck.device_revoke", map[string]any{"device": d.ID}); code != http.StatusPreconditionRequired || !strings.Contains(string(out), "passkey") {
			t.Fatalf("a device with no passkey revokes no other device: %d %s", code, out)
		}
	}
	for _, k := range keys {
		if code, out := tv.Call("deck.passkey_revoke", map[string]any{"passkey": k.ID}); code != http.StatusPreconditionRequired || !strings.Contains(string(out), "passkey") {
			t.Fatalf("a device with no passkey revokes no passkey: %d %s", code, out)
		}
	}
	tv.Must("deck.device_revoke", map[string]any{"device": mine}, nil)
	if code, _ := tv.Call("deck.menu_get", map[string]any{}); code != 401 {
		t.Fatalf("the TV signs itself out without a passkey: %d", code)
	}
}
