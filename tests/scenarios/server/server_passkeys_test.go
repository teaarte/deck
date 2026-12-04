package server

import (
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"deck2/tests/harness"
)

const iPhone = "Mozilla/5.0 (iPhone; CPU iPhone OS 26_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/26.1 Mobile/15E148 Safari/604.1"

type passkey struct {
	ID      int64
	Name    string
	Site    string
	Devices int64
	Revoked bool
}

type browserDevice struct {
	device
	PasskeyID int64 `json:"passkey_id"`
	Push      bool
}

func browsers(t *testing.T, e *harness.Env) []browserDevice {
	t.Helper()
	var ds []browserDevice
	e.Must("deck.devices_list", map[string]any{}, &ds)
	return ds
}

func named(ds []browserDevice, name string) browserDevice {
	i := slices.IndexFunc(ds, func(d browserDevice) bool { return d.Name == name })
	if i < 0 {
		return browserDevice{}
	}
	return ds[i]
}

func subscribe(t *testing.T, c harness.Client, endpoint string) {
	t.Helper()
	c.Must("deck.push_subscribe", map[string]any{"endpoint": endpoint, "p256dh": "k", "auth": "a"}, nil)
}

// pairLink pairs a browser by a new link of pair_link at deck's https address.
func pairLink(t *testing.T, e *harness.Env, p *harness.Passkey) (string, error) {
	t.Helper()
	var link struct{ Code string }
	e.Must("deck.pair_link", map[string]any{}, &link)
	return p.Pair(e.URL, e.Https(), link.Code, "")
}

// refusedUnknown checks a passkey signs in at deck.localhost no browser deck does not know as a device, and says how
// it pairs.
func refusedUnknown(t *testing.T, e *harness.Env, p *harness.Passkey, why string) {
	t.Helper()
	_, err := p.Login(e.URL, e.Here)
	if err == nil || !strings.Contains(err.Error(), "403") || !strings.Contains(err.Error(), "pair this device by a link from another device or by deck pair") {
		t.Fatalf("%s: %v", why, err)
	}
	req, _ := http.NewRequest("POST", e.URL+"/auth/login/begin", strings.NewReader("{}"))
	u, _ := url.Parse(e.Here)
	req.Host = u.Host
	req.Header.Set("Origin", e.Here)
	req.Header.Set("Deck-Lang", "ru")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if b, _ := io.ReadAll(resp.Body); resp.StatusCode != 403 || !strings.Contains(string(b), "свяжите это устройство ссылкой с другого устройства") {
		t.Fatalf("the refusal speaks the owner's language: %d %s", resp.StatusCode, b)
	}
}

// TestOnePasskeySignsInEachBrowserAsADeviceOfItsOwn: a link pairs a browser by the synced passkey it holds, a device
// of its own with its own pushes, revoked alone; revoking the passkey signs both out and refuses it.
func TestOnePasskeySignsInEachBrowserAsADeviceOfItsOwn(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	mac, macCookie := pairSecond(t, e, "Mac — Safari")
	phone := mac.Synced()
	phone.Agent = iPhone
	phoneCookie, err := pairLink(t, e, phone)
	if err != nil {
		t.Fatal(err)
	}
	ds := browsers(t, e)
	m, p := named(ds, "Mac — Safari"), named(ds, "iPhone — Safari")
	if m.ID == 0 || p.ID == 0 || m.ID == p.ID || m.PasskeyID == 0 || m.PasskeyID != p.PasskeyID || p.Passkey != "Mac — Safari" {
		t.Fatalf("a link pairs the phone by the Mac's passkey as a device of its own, named by its browser: %+v", ds)
	}
	var ks []passkey
	e.Must("deck.passkeys_list", map[string]any{}, &ks)
	if k := ks[slices.IndexFunc(ks, func(k passkey) bool { return k.ID == m.PasskeyID })]; len(ks) != 2 || k.Devices != 2 || !strings.HasPrefix(e.Https(), "https://"+k.Site) {
		t.Fatalf("the passkey the phone holds signs in two devices at its address, and no second one is made: %+v", ks)
	}
	if phoneCookie, err = phone.Login(e.URL, e.Https()); err != nil {
		t.Fatalf("the paired phone signs in by the passkey: %v", err)
	}

	again, err := mac.Login(e.URL, e.Https())
	if err != nil {
		t.Fatal(err)
	}
	if after := browsers(t, e); len(after) != len(ds) {
		t.Fatalf("the Mac signs in again as its own device: %+v", after)
	}
	macCookie = again
	var on []browserDevice
	e.Signed(macCookie).Must("deck.devices_list", map[string]any{}, &on)
	if !named(on, "Mac — Safari").This {
		t.Fatalf("the Mac's new session is on its device: %+v", on)
	}

	subscribe(t, e.Signed(macCookie), "https://push.example/mac")
	subscribe(t, e.Signed(phoneCookie), "https://push.example/phone")
	ds = browsers(t, e)
	if !named(ds, "Mac — Safari").Push || !named(ds, "iPhone — Safari").Push {
		t.Fatalf("each browser keeps its own pushes: %+v", ds)
	}

	e.Must("deck.device_revoke", map[string]any{"device": p.ID}, nil)
	if code, _ := e.Signed(phoneCookie).Call("deck.menu_get", map[string]any{}); code != 401 {
		t.Fatalf("the revoked phone is signed out: %d", code)
	}
	if code, out := e.Signed(macCookie).Call("deck.menu_get", map[string]any{}); code != 200 {
		t.Fatalf("the Mac stays signed in: %d %s", code, out)
	}
	if ds = browsers(t, e); !named(ds, "Mac — Safari").Push || named(ds, "iPhone — Safari").Push {
		t.Fatalf("the Mac keeps its pushes, the phone has none: %+v", ds)
	}
	// Over https the passkey the revoked phone holds signs it in again; only revoking the passkey keeps it out.
	if phoneCookie, err = phone.Login(e.URL, e.Https()); err != nil {
		t.Fatal(err)
	}
	if ds = browsers(t, e); len(ds) != 4 || ds[3].Name != "iPhone — Safari" || ds[3].Revoked || ds[3].ID == p.ID || ds[3].PasskeyID != m.PasskeyID {
		t.Fatalf("the passkey signs the revoked phone in again as a new device of the same passkey: %+v", ds)
	}

	// A second passkey made in the Mac's browser signs it in as the same device and ends the sessions of the first.
	var link struct{ Code string }
	e.Must("deck.pair_link", map[string]any{}, &link)
	second := mac.Another()
	if _, err := second.Pair(e.URL, e.Https(), link.Code, ""); err != nil {
		t.Fatal(err)
	}
	if after := browsers(t, e); len(after) != len(ds) || named(after, "Mac — Safari").PasskeyID == m.PasskeyID {
		t.Fatalf("the Mac stays one device, now of its second passkey: %+v", after)
	}
	if code, _ := e.Signed(macCookie).Call("deck.menu_get", map[string]any{}); code != 401 {
		t.Fatalf("the session of the first passkey on the device ends: %d", code)
	}
	if macCookie, err = mac.Login(e.URL, e.Https()); err != nil {
		t.Fatal(err)
	}
	m = named(browsers(t, e), "Mac — Safari")
	if m.PasskeyID != p.PasskeyID {
		t.Fatalf("the first passkey signs the Mac in again: %+v", m)
	}

	macStream, phoneStream := stream(t, e, macCookie), stream(t, e, phoneCookie)
	e.Must("deck.passkey_revoke", map[string]any{"passkey": m.PasskeyID}, nil)
	harness.Receive(t, "the stream of the Mac to end", macStream)
	harness.Receive(t, "the stream of the phone to end", phoneStream)
	for _, c := range []string{macCookie, phoneCookie} {
		if code, _ := e.Signed(c).Call("deck.menu_get", map[string]any{}); code != 401 {
			t.Fatalf("a revoked passkey signs every device of it out: %d", code)
		}
	}
	if _, err := phone.Login(e.URL, e.Https()); err == nil {
		t.Fatal("a revoked passkey signs nothing in")
	}
	e.Must("deck.passkeys_list", map[string]any{}, &ks)
	if !ks[slices.IndexFunc(ks, func(k passkey) bool { return k.ID == m.PasskeyID })].Revoked {
		t.Fatalf("the list says the passkey is revoked: %+v", ks)
	}
	for _, d := range browsers(t, e) {
		if d.PasskeyID == m.PasskeyID && !d.Revoked {
			t.Fatalf("the devices of a revoked passkey are revoked: %+v", d)
		}
	}
	e.Refused("deck.passkey_revoke", map[string]any{"passkey": m.PasskeyID}, 404, "may still sign in")
	e.Must("deck.menu_get", map[string]any{}, nil)
}

// feedNote is the text of deck's note in the owner's feed that names text, empty when there is none.
func feedNote(t *testing.T, e *harness.Env, text string) string {
	t.Helper()
	var feed []struct{ Text string }
	e.Must("deck.feed_list", map[string]any{"kind": "note"}, &feed)
	for _, f := range feed {
		if strings.Contains(f.Text, text) {
			return f.Text
		}
	}
	return ""
}

// TestASyncedPasskeySignsInANewBrowser: over https a synced passkey signs a browser deck does not know in as a new
// device a feed note names; over plain http it pairs by a link. spec: DATA-008, DDATA-007
func TestASyncedPasskeySignsInANewBrowser(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	mac, _ := pairSecond(t, e, "Mac — Safari")
	phone := mac.Synced()
	phone.Agent = iPhone
	if phone.Mark() != "" {
		t.Fatal("the synced browser has no device cookie")
	}
	before := browsers(t, e)
	refusedUnknown(t, e, phone, "over plain http a synced passkey does not sign a new browser in")
	if after := browsers(t, e); len(after) != len(before) || feedNote(t, e, "A new device") != "" {
		t.Fatalf("a refused browser gets no device and no note: %+v", after)
	}

	cookie, err := phone.Login(e.URL, e.Https())
	if err != nil {
		t.Fatalf("over https the synced passkey signs the new browser in: %v", err)
	}
	if phone.Mark() == "" {
		t.Fatal("the new browser keeps the mark of its new device")
	}
	ds := browsers(t, e)
	m, p := named(ds, "Mac — Safari"), named(ds, "iPhone — Safari")
	if len(ds) != len(before)+1 || p.ID == 0 || p.ID == m.ID || p.PasskeyID != m.PasskeyID || p.Revoked {
		t.Fatalf("the new browser is a device of its own by the Mac's passkey, named by its browser: %+v", ds)
	}
	var on []browserDevice
	e.Signed(cookie).Must("deck.devices_list", map[string]any{}, &on)
	if !named(on, "iPhone — Safari").This {
		t.Fatalf("the session is on the new device: %+v", on)
	}
	if note := feedNote(t, e, "A new device"); !strings.Contains(note, "iPhone — Safari") || !strings.Contains(note, "Mac — Safari") {
		t.Fatalf("the feed names the new device and the passkey that signed it in: %q", note)
	}

	if _, err := phone.Login(e.URL, e.Https()); err != nil {
		t.Fatal(err)
	}
	if after := browsers(t, e); len(after) != len(ds) {
		t.Fatalf("the browser signs in again as its own device: %+v", after)
	}
	var feed []struct{ Text string }
	e.Must("deck.feed_list", map[string]any{"kind": "note"}, &feed)
	if n := len(slices.DeleteFunc(feed, func(f struct{ Text string }) bool { return !strings.Contains(f.Text, "A new device") })); n != 1 {
		t.Fatalf("a known device signing in again writes no note: %d", n)
	}

	// A passkey made at deck.localhost on a browser deck does not know is refused there too.
	var link struct{ Links []string }
	e.Must("deck.pair_link", map[string]any{}, &link)
	here := harness.NewPasskey()
	if _, err := here.Pair(e.URL, e.Here, harness.Code(link.Links[1]), "laptop"); err != nil {
		t.Fatal(err)
	}
	refusedUnknown(t, e, here.Synced(), "over plain http a passkey of deck.localhost signs in no new browser")
}

// TestTheOwnerRenamesAPasskeyAndStopsThePushesOfADevice: a passkey takes the name the owner gives it, a device stops
// getting pushes while it stays signed in; an empty name and a passkey or device that is not there are refused.
func TestTheOwnerRenamesAPasskeyAndStopsThePushesOfADevice(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	_, cookie := pairSecond(t, e, "Mac — Safari")
	mac := named(browsers(t, e), "Mac — Safari")
	e.Must("deck.passkey_rename", map[string]any{"passkey": mac.PasskeyID, "name": "  Work laptop  "}, nil)
	var ks []passkey
	e.Must("deck.passkeys_list", map[string]any{}, &ks)
	if i := slices.IndexFunc(ks, func(k passkey) bool { return k.ID == mac.PasskeyID }); i < 0 || ks[i].Name != "Work laptop" {
		t.Fatalf("the passkey has the owner's name: %+v", ks)
	}
	e.Refused("deck.passkey_rename", map[string]any{"passkey": mac.PasskeyID, "name": " "}, 422, "a passkey needs a name")
	e.Refused("deck.passkey_rename", map[string]any{"passkey": 9999, "name": "x"}, 404, "no passkey 9999")

	subscribe(t, e.Signed(cookie), "https://push.example/mac")
	if !named(browsers(t, e), "Mac — Safari").Push {
		t.Fatal("the Mac gets pushes")
	}
	e.Must("deck.push_unsubscribe", map[string]any{"device": mac.ID}, nil)
	if d := named(browsers(t, e), "Mac — Safari"); d.Push || d.Revoked {
		t.Fatalf("the Mac gets no pushes and stays signed in: %+v", d)
	}
	if code, out := e.Signed(cookie).Call("deck.menu_get", map[string]any{}); code != 200 {
		t.Fatalf("the Mac stays signed in: %d %s", code, out)
	}
	e.Refused("deck.push_unsubscribe", map[string]any{"device": mac.ID}, 404, "no such device")
}

// TestTheSessionsOfADeviceBeforePasskeysSettleOnTheirBrowsers: of two sessions the passkey migration left unsettled on
// one device, the first browser to call keeps it, the other gets its own, neither its pushes; one of pushes stays one.
func TestTheSessionsOfADeviceBeforePasskeysSettleOnTheirBrowsers(t *testing.T) {
	t.Parallel()
	e := harness.New(t)
	mac, macCookie := pairSecond(t, e, "MacBook")
	phoneCookie, err := pairLink(t, e, mac.Synced())
	if err != nil {
		t.Fatal(err)
	}
	ds := browsers(t, e)
	m, p := named(ds, "MacBook"), ds[len(ds)-1]
	// The deck before kept the phone's session on the device of the passkey it signed in with.
	e.SQL(`UPDATE session SET device_id = ? WHERE device_id = ?`, m.ID, p.ID)
	// Nor had it a device of the phone.
	e.SQL(`DELETE FROM device WHERE id = ?`, p.ID)
	// One of the two browsers took the pushes of the device.
	e.SQL(`UPDATE device SET push_endpoint = 'https://push.example/one', push_p256dh = 'k', push_auth = 'a' WHERE id = ?`, m.ID)
	// Pushes subscribed before passkeys stayed a device with no passkey.
	e.SQL(`INSERT INTO device (workspace_id, kind, name, push_endpoint, push_p256dh, push_auth) VALUES (1, 'browser', 'old phone', 'https://push.example/old', 'k', 'a')`)
	// What the migration to passkeys left: sessions not settled on their browsers.
	e.SQL(`UPDATE session SET settled = 0`)
	// Nor had the device the mark of a browser.
	e.SQL(`UPDATE device SET mark = NULL WHERE id = ?`, m.ID)
	e = e.Restart()

	ds = browsers(t, e)
	if d := named(ds, "MacBook"); d.ID != m.ID || d.PasskeyID != m.PasskeyID || d.Passkey != "MacBook" {
		t.Fatalf("the device keeps its passkey, of the same id: %+v", ds)
	}
	if d := named(ds, "old phone"); d.ID == 0 || d.Passkey != "" || d.PasskeyID != 0 || !d.Push || d.Revoked {
		t.Fatalf("a device of pushes only stays one with no passkey: %+v", ds)
	}
	var on []browserDevice
	e.Signed(macCookie).Must("deck.devices_list", map[string]any{}, &on)
	if !named(on, "MacBook").This {
		t.Fatalf("the first browser to call keeps the device: %+v", on)
	}
	e.Signed(phoneCookie).Must("deck.devices_list", map[string]any{}, &on)
	i := slices.IndexFunc(on, func(d browserDevice) bool { return d.This })
	if i < 0 || on[i].ID == m.ID || on[i].PasskeyID != m.PasskeyID || len(on) != len(ds)+1 {
		t.Fatalf("the other browser gets a device of its own by the same passkey: %+v", on)
	}
	e.Signed(phoneCookie).Must("deck.devices_list", map[string]any{}, &on)
	if len(on) != len(ds)+1 {
		t.Fatalf("a session settles once: %+v", on)
	}
	if named(on, "MacBook").Push || on[i].Push {
		t.Fatalf("the pushes of a device two browsers shared stop, as either may have had them: %+v", on)
	}
	e.Must("deck.device_revoke", map[string]any{"device": on[i].ID}, nil)
	if code, _ := e.Signed(phoneCookie).Call("deck.menu_get", map[string]any{}); code != 401 {
		t.Fatalf("the phone's device is revoked alone: %d", code)
	}
	if code, out := e.Signed(macCookie).Call("deck.menu_get", map[string]any{}); code != 200 {
		t.Fatalf("the Mac stays signed in: %d %s", code, out)
	}
}
