package modules

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strings"

	"deck2/internal/docs"
	"deck2/internal/egress"
	"deck2/internal/events"
	"deck2/internal/fault"
	"deck2/internal/registry"
	"deck2/internal/release"
	"deck2/internal/settings"
	"deck2/internal/untrusted"
)

// The limits of the library's index: its size in bytes and its entries.
const (
	maxIndex   = 1 << 20
	maxEntries = 1000
)

// libraryEntry is a module of the library: its name, link, version, sha256 and author; Refused says why deck does not
// take it. spec: MOD-028
type libraryEntry struct {
	Name    string `json:"name"`
	Link    string `json:"link"`
	Version string `json:"version"`
	SHA256  string `json:"sha256"`
	Author  string `json:"author"`
	Refused string `json:"refused,omitempty"`
}

type libraryListIn struct{}

// libraryList reads the index of the library of modules at the address of the setting module_library.
func (s *Service) libraryList(ctx context.Context, act registry.Actor, _ libraryListIn) ([]libraryEntry, error) {
	link := settings.Library(ctx, s.St.Q, act.Workspace)
	if link == "" {
		return nil, registry.NotFound("no library of modules is set: the owner sets module_library")
	}
	return readIndex(ctx, link)
}

// readIndex reads the index of a library at its https link.
func readIndex(ctx context.Context, link string) ([]libraryEntry, error) {
	resp, err := egress.Fetch(ctx, egress.With(egress.Policy{}, link), link)
	if err != nil {
		return nil, fault.New(fault.Network, fmt.Sprintf("deck: the library at %s: %v", link, err))
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.Request.URL.Scheme != "https" {
		return nil, fault.New(fault.Network, fmt.Sprintf("deck: the library at %s answered %s", link, resp.Status))
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxIndex+1))
	if err != nil {
		return nil, fault.New(fault.Network, fmt.Sprintf("deck: the library at %s: %v", link, err))
	}
	if len(body) > maxIndex {
		return nil, registry.Refuse("the index of the library at %s is over %d bytes", link, maxIndex)
	}
	var raw []json.RawMessage
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, registry.Refuse("the index of the library at %s is not a JSON list: %v", link, err)
	}
	if len(raw) > maxEntries {
		return nil, registry.Refuse("the index of the library at %s has %d entries, over %d", link, len(raw), maxEntries)
	}
	out := make([]libraryEntry, 0, len(raw))
	for _, r := range raw {
		var e libraryEntry
		if err := json.Unmarshal(r, &e); err != nil {
			out = append(out, libraryEntry{Refused: "the entry is not an object of name, link, version, sha256 and author"})
			continue
		}
		e.Name, e.Version, e.Author = untrusted.Flat(e.Name, 200), untrusted.Flat(e.Version, 100), untrusted.Flat(e.Author, 200)
		e.Refused = entryRefused(e)
		out = append(out, e)
	}
	return out, nil
}

// entryRefused is why an entry of the index is not taken; empty when it is.
func entryRefused(e libraryEntry) string {
	u, err := url.Parse(e.Link)
	_, hexErr := hex.DecodeString(e.SHA256)
	switch {
	case e.Name == "":
		return "it names no module"
	case len(e.Link) > 2048 || err != nil || u.Scheme != "https" || u.Hostname() == "":
		return "its link is not an https address"
	case e.SHA256 == "":
		return "it has no sha256"
	case len(e.SHA256) != 64 || hexErr != nil || strings.ToLower(e.SHA256) != e.SHA256:
		return "its sha256 is not 64 lowercase hex digits"
	case e.Version == "":
		return "it has no version"
	case e.Author == "":
		return "it has no author"
	}
	return ""
}

// The limits of a .zip of a module deck downloads: packed, and the sum of the sizes its entries unpack to.
const (
	maxPacked   = docs.MaxFolder
	maxUnpacked = docs.MaxFolder
)

// index is the library's index of the workspace; nil, and no error, when no library is set.
func (s *Service) index(ctx context.Context, workspace int64) ([]libraryEntry, error) {
	lib := settings.Library(ctx, s.St.Q, workspace)
	if lib == "" {
		return nil, nil
	}
	return readIndex(ctx, lib)
}

// entryOf is the entry of the index at link; nil when the index has none.
func entryOf(es []libraryEntry, link string) *libraryEntry {
	for i := range es {
		if es[i].Link == link {
			return &es[i]
		}
	}
	return nil
}

// linkOf checks that the owner gives a module's link and that it is an https address.
func linkOf(act registry.Actor, link string) (*url.URL, error) {
	if act.Kind != registry.Owner {
		return nil, registry.Refuse("only the owner installs a module by a link")
	}
	u, err := url.Parse(link)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || len(link) > 2048 {
		return nil, registry.Invalid("%s is not an https address", untrusted.Flat(link, 200))
	}
	return u, nil
}

// ReadLink downloads and reads the .zip of a module at an https link, an entry's checked by its sha256; version is
// the entry's, empty for a link not in the library; unread is why the library's index did not read. spec: MOD-029
func (s *Service) ReadLink(ctx context.Context, act registry.Actor, link string) (files []docs.File, skipped []string, name, version, unread string, err error) {
	u, err := linkOf(act, link)
	if err != nil {
		return nil, nil, "", "", "", err
	}
	es, err := s.index(ctx, act.Workspace)
	if err != nil {
		unread = strings.TrimPrefix(err.Error(), "deck: ")
	}
	files, skipped, name, version, err = s.fetch(ctx, u, entryOf(es, link))
	return files, skipped, name, version, unread, err
}

// ReadUpdate downloads the newest version of the module installed from link at version installed: the newest entry
// of the name the entry of link gives, when above installed. spec: MOD-030
func (s *Service) ReadUpdate(ctx context.Context, act registry.Actor, link, installed string) (files []docs.File, skipped []string, next, version string, err error) {
	u, err := linkOf(act, link)
	if err != nil {
		return nil, nil, "", "", err
	}
	es, err := s.index(ctx, act.Workspace)
	if err != nil {
		why := strings.TrimPrefix(err.Error(), "deck: ")
		if f := fault.Failure(err); f != nil {
			return nil, nil, "", "", fault.New(f.Type, "deck: the library did not read, so it gives no newer version: "+why)
		}
		return nil, nil, "", "", registry.Refuse("the library did not read, so it gives no newer version: %s", why)
	}
	cur := entryOf(es, link)
	switch {
	case cur == nil && installed != "":
		return nil, nil, "", "", registry.Refuse("the library no longer lists %s, the link this module came from", link)
	case cur == nil:
		files, skipped, _, version, err = s.fetch(ctx, u, nil)
		return files, skipped, link, version, err
	case cur.Name == "":
		return nil, nil, "", "", registry.Refuse("the library's entry of %s is not taken: %s", link, cur.Refused)
	}
	best := cur
	for i := range es {
		e := &es[i]
		if e.Name == cur.Name && e.Refused == "" && newer(e.Version, best.Version) && newer(e.Version, installed) {
			best = e
		}
	}
	if u, err = url.Parse(best.Link); err != nil {
		return nil, nil, "", "", registry.Invalid("%s is not an https address", untrusted.Flat(best.Link, 200))
	}
	files, skipped, _, version, err = s.fetch(ctx, u, best)
	return files, skipped, best.Link, version, err
}

// newer reports whether version a is above b, each read as major, minor and patch.
func newer(a, b string) bool {
	x, y := release.Numbers(a), release.Numbers(b)
	return x != nil && (y == nil || slices.Compare(x, y) > 0)
}

// fetch downloads and reads the .zip at u, checked by the sha256 of entry when it is one of the library.
func (s *Service) fetch(ctx context.Context, u *url.URL, entry *libraryEntry) (files []docs.File, skipped []string, name, version string, err error) {
	link := u.String()
	if entry != nil && entry.Refused != "" {
		return nil, nil, "", "", registry.Refuse("the library's entry of %s is not taken: %s", link, entry.Refused)
	}
	resp, err := egress.Download(ctx, egress.With(egress.Policy{}, link), link)
	if err != nil {
		return nil, nil, "", "", fault.New(fault.Network, fmt.Sprintf("deck: %s: %v", link, err))
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.Request.URL.Scheme != "https" {
		return nil, nil, "", "", fault.New(fault.Network, fmt.Sprintf("deck: %s answered %s", link, resp.Status))
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxPacked+1))
	if err != nil {
		return nil, nil, "", "", fault.New(fault.Network, fmt.Sprintf("deck: %s: %v", link, err))
	}
	if len(body) > maxPacked {
		return nil, nil, "", "", registry.Refuse("the .zip at %s is over %d bytes", link, maxPacked)
	}
	if entry != nil {
		sum := sha256.Sum256(body)
		if got := hex.EncodeToString(sum[:]); got != entry.SHA256 {
			return nil, nil, "", "", registry.Refuse("the .zip at %s has sha256 %s, not %s of the library", link, got, entry.SHA256)
		}
		version = entry.Version
	}
	zr, err := zip.NewReader(bytes.NewReader(body), int64(len(body)))
	if err != nil {
		return nil, nil, "", "", registry.Invalid("the file at %s is not a .zip: %v", link, err)
	}
	var unpacked uint64
	for _, e := range zr.File {
		if unpacked += e.UncompressedSize64; unpacked > maxUnpacked {
			return nil, nil, "", "", registry.Refuse("the .zip at %s unpacks to over %d bytes", link, maxUnpacked)
		}
	}
	files, skipped, name, err = readZip(path.Base(u.Path), bytes.NewReader(body), int64(len(body)))
	return files, skipped, name, version, err
}

func (s *Service) libraryCommands() []*registry.Command {
	return []*registry.Command{
		registry.Read("library_list", "Module library",
			"Lists the modules of the library the setting module_library names: name, link, version, sha256, author; refused says why one is not taken.",
			registry.OwnerSide, s.libraryList).Brief("name", "version", "refused").Brings(registry.FromOutside).On(events.Settings),
	}
}
