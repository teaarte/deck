package browser

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"deck2/tests/harness"
)

type device struct {
	ID        int64
	Name      string
	PasskeyID int64 `json:"passkey_id"`
	Revoked   bool
}

func passkeys(e *harness.Env) []struct{ ID int64 } {
	var ks []struct{ ID int64 }
	e.Must("deck.passkeys_list", map[string]any{}, &ks)
	return ks
}

func devices(e *harness.Env) []device {
	var ds []device
	e.Must("deck.devices_list", map[string]any{}, &ds)
	return ds
}

// TestRealBrowserSignsInWithAPasskey: Chromium pairs with a virtual passkey, signs in by it again as the same device,
// makes a link with a QR code; a revoked device signs in anew by its passkey, a revoked passkey not; localhost goes on.
func TestRealBrowserSignsInWithAPasskey(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t)
	b := Open(t)
	b.authenticator()
	b.signIn(e, e.Https(), "#/deck/settings?tab=Devices")
	b.until("the browser among the devices, marked as this one", `[...document.querySelectorAll('tr')].some((r) => r.innerText.includes('BROWSER') && r.innerText.toLowerCase().includes('you are here'))`)

	b.call("browser_run_code_unsafe", map[string]any{"code": `async (page) => { await page.context().clearCookies({ name: '__Host-deck' }); await page.reload(); }`})
	b.until("the page that signs in with a passkey", `document.querySelector('[data-signin="passkey"]')`)
	b.shot("signin-passkey")
	b.press(`[data-signin="passkey"]`)
	b.until("the client signed in again", `!document.querySelector('[data-signin-page]') && document.querySelector('#root > *')`)
	if ds := devices(e); len(ds) != 2 {
		t.Fatalf("the browser signs in again as its own device: %+v", ds)
	}

	b.open(b.base + "/#/deck/settings?tab=Devices&dialog=pair")
	b.until("the form of a link", `document.querySelector('[data-form="deck.pair_link"] [data-submit]')`)
	b.eval(`(document.querySelector('[data-form="deck.pair_link"] [data-submit]').click(), '')`)
	b.until("the link with its QR code", `document.querySelector('[data-result="image"]') && document.querySelector('[data-outcome="done"]').innerText.includes('#pair=')`)
	b.shot("signin-pair-link")

	mine := func() device {
		for _, d := range devices(e) {
			if d.Name == "the test's browser" && !d.Revoked {
				return d
			}
		}
		return device{}
	}
	d := mine()
	keys := len(passkeys(e))
	e.Must("deck.device_revoke", map[string]any{"device": d.ID}, nil)
	b.until("a revoked browser signed out", `document.querySelector('[data-signin="passkey"]')`)
	b.press(`[data-signin="passkey"]`)
	// Over https the passkey the revoked browser holds signs it in again, as a new device.
	b.until("the revoked browser signed in again by its passkey", `!document.querySelector('[data-signin-page]') && document.querySelector('#root > *')`)
	again := devices(e)[len(devices(e))-1]
	if again.ID == d.ID || again.PasskeyID != d.PasskeyID || again.Revoked || len(passkeys(e)) != keys {
		t.Fatalf("the passkey signs the revoked browser in again as a new device, and makes no passkey: %+v", devices(e))
	}
	e.Must("deck.passkey_revoke", map[string]any{"passkey": d.PasskeyID}, nil)
	b.until("a browser of a revoked passkey signed out", `document.querySelector('[data-signin="passkey"]')`)
	b.press(`[data-signin="passkey"]`)
	b.until("a revoked passkey refused", `document.querySelector('[data-signin-error]')`)

	b.open(e.Local + "/")
	b.until("deck by localhost goes to deck.localhost, where a browser signs in", `location.origin === '`+e.Here+`' && document.querySelector('[data-signin="passkey"]')`)
}

// TestRealBrowserTwoBrowsersOfOnePasskeyAreTwoDevices: a passkey copied to a second Chromium, as a synced one is, signs
// it in over https as a device of its own; a revoke of one leaves the other.
func TestRealBrowserTwoBrowsersOfOnePasskeyAreTwoDevices(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t)
	a := Open(t)
	a.authenticator()
	a.signIn(e, e.Https(), "#/deck/settings?tab=Devices")
	a.call("browser_run_code_unsafe", map[string]any{"code": `async (page) => {
  const { credentials } = await page.deckAuthn.send('WebAuthn.getCredentials', { authenticatorId: page.deckAuthnId });
  await page.evaluate((c) => { window.deckPasskey = c }, JSON.stringify(credentials[0]));
}`})
	cred := a.eval("window.deckPasskey")
	if !json.Valid([]byte(cred)) {
		t.Fatalf("the passkey of the first browser: %s", cred)
	}

	b := Open(t)
	b.authenticator()
	b.call("browser_run_code_unsafe", map[string]any{"code": `async (page) => {
  await page.deckAuthn.send('WebAuthn.addCredential', { authenticatorId: page.deckAuthnId, credential: ` + cred + ` });
}`})
	b.open(e.Https() + "/?owner=1#/deck/settings?tab=Devices")
	b.until("the page that signs in", `document.querySelector('[data-signin="passkey"]')`)
	b.press(`[data-signin="passkey"]`)
	b.until("the client signed in by the synced passkey", `!document.querySelector('[data-signin-page]') && document.querySelector('#root > *')`)
	b.base, b.paired = e.Https(), true
	ds := devices(e)
	first, second := ds[len(ds)-2], ds[len(ds)-1]
	if first.Name != "the test's browser" || second.ID == first.ID || second.PasskeyID != first.PasskeyID || !strings.HasSuffix(second.Name, " — Chrome") {
		t.Fatalf("the second browser signs in by the same passkey as a device of its own, named by its browser: %+v", ds)
	}
	if len(passkeys(e)) != 2 {
		t.Fatalf("the synced passkey makes no second one: %+v", passkeys(e))
	}
	mark := `[...document.querySelectorAll('tr')].some((r) => r.innerText.includes(%q) && r.innerText.toLowerCase().includes('you are here'))`
	a.until("the first browser marked as this one", fmt.Sprintf(mark, "the test's browser"))
	b.until("the second browser marked as this one", fmt.Sprintf(mark, second.Name))
	b.shot("signin-two-browsers")

	e.Must("deck.device_revoke", map[string]any{"device": second.ID}, nil)
	b.until("the revoked second browser signed out", `document.querySelector('[data-signin="passkey"]')`)
	a.open(a.base + "/#/deck/settings?tab=Devices")
	a.until("the first browser still signed in", fmt.Sprintf(mark, "the test's browser"))

	e.Must("deck.passkey_revoke", map[string]any{"passkey": first.PasskeyID}, nil)
	a.until("the first browser signed out with its passkey", `document.querySelector('[data-signin="passkey"]')`)
	b.press(`[data-signin="passkey"]`)
	b.until("the revoked passkey refused in the second browser", `document.querySelector('[data-signin-error]')`)
}

// TestRealBrowserTouchesThePasskeyForWhatTrustsForLong: a link that pairs a device, made five minutes after the browser
// last touched its passkey, waits for a touch; Cancel leaves it unmade, a touch makes it and lets the next one through.
func TestRealBrowserTouchesThePasskeyForWhatTrustsForLong(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t, harness.WithClock())
	b := Open(t)
	b.authenticator()
	b.signIn(e, e.Https(), "#/deck/settings?tab=Devices&dialog=pair")
	submit := `(document.querySelector('[data-form="deck.pair_link"] [data-submit]').click(), '')`
	b.until("the form of a link", `document.querySelector('[data-form="deck.pair_link"] [data-submit]')`)
	e.Clock.Add(5*time.Minute + time.Second)
	b.eval(submit)
	b.until("the ask to touch the passkey", `document.querySelector('[data-touch="passkey"]')`)
	b.shot("signin-touch-key")
	if why := b.eval(`document.querySelector('[data-touch-why]').innerText`); why == "" || strings.HasPrefix(why, "deck: ") {
		t.Fatalf("the dialog says why in deck's words, without its prefix: %q", why)
	}
	b.eval(`([...document.querySelectorAll('[data-touch-key] button')].find((x) => !x.hasAttribute('data-touch')).click(), '')`)
	b.until("no link without a touch, and deck's word why", `!document.querySelector('[data-touch="passkey"]') && !document.querySelector('[data-outcome="done"]') && document.body.innerText.toLowerCase().includes('passkey')`)

	b.eval(submit)
	b.until("the ask to touch the passkey again", `document.querySelector('[data-touch="passkey"]')`)
	// The authenticator holds no passkey for one touch, which then fails.
	b.call("browser_run_code_unsafe", map[string]any{"code": `async (page) => {
  const { credentials } = await page.deckAuthn.send('WebAuthn.getCredentials', { authenticatorId: page.deckAuthnId });
  page.deckKept = credentials;
  await page.deckAuthn.send('WebAuthn.clearCredentials', { authenticatorId: page.deckAuthnId });
}`})
	b.press(`[data-touch="passkey"]`)
	b.until("a touch that failed says try again", `document.querySelector('[data-touch-error]')?.innerText.includes('try again')`)
	b.call("browser_run_code_unsafe", map[string]any{"code": `async (page) => {
  for (const credential of page.deckKept) await page.deckAuthn.send('WebAuthn.addCredential', { authenticatorId: page.deckAuthnId, credential });
}`})
	b.press(`[data-touch="passkey"]`)
	b.until("the link made after the touch", `!document.querySelector('[data-touch="passkey"]') && document.querySelector('[data-outcome="done"]')?.innerText.includes('#pair=')`)
	e.Clock.Add(4 * time.Minute)
	first := b.eval(`document.querySelector('[data-outcome="done"]').innerText`)
	b.eval(submit)
	js, _ := json.Marshal(first)
	b.until("a second link within five minutes of the touch, asked nothing", `!document.querySelector('[data-touch="passkey"]') && document.querySelector('[data-outcome="done"]')?.innerText.includes('#pair=') && document.querySelector('[data-outcome="done"]').innerText !== `+string(js))
	if ds := devices(e); len(ds) != 2 {
		t.Fatalf("a touch signs the same browser in again as its own device: %+v", ds)
	}
}

// TestPairingPromptOverTheDialog: the passkey prompt a pairing link waits for opens above the dialog that makes the
// link, so its button is what the owner sees and presses there. spec: DATA-008
func TestPairingPromptOverTheDialog(t *testing.T) {
	harness.Needs(t, "DECK_REAL_BROWSER")
	t.Parallel()
	e := harness.New(t, harness.WithClock())
	b := Open(t)
	b.authenticator()
	b.signIn(e, e.Https(), "#/deck/settings?tab=Devices&dialog=pair")
	b.until("the dialog with the form of a link", `document.querySelector('[data-dialog="pair"] [data-form="deck.pair_link"] [data-submit]')`)
	e.Clock.Add(5*time.Minute + time.Second)
	b.eval(`(document.querySelector('[data-form="deck.pair_link"] [data-submit]').click(), '')`)
	top := `(() => { const x = document.querySelector('[data-touch="passkey"]'); if (!x) return false;
  const r = x.getBoundingClientRect(); const at = document.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2);
  return !!at && x.contains(at) && !!document.querySelector('[data-dialog="pair"] [data-form="deck.pair_link"]'); })()`
	b.until("the passkey prompt on top of the open dialog", top)
	b.shot("signin-touch-over-dialog")
	b.press(`[data-touch="passkey"]`)
	b.until("the link made in the dialog after the touch", `!document.querySelector('[data-touch="passkey"]') && document.querySelector('[data-dialog="pair"] [data-outcome="done"]')?.innerText.includes('#pair=')`)
}
