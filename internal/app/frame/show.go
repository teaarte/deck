package frame

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"sync"

	"deck2/internal/access"
	"deck2/internal/docs"
	"deck2/internal/events"
	"deck2/internal/manifest"
	"deck2/internal/registry"
)

// shows are the newest screen the master showed on each device, by device; a restart forgets them. spec: MST-035
type shows struct {
	mu   sync.Mutex
	next int64
	of   map[int64]shown
}

// shown is a screen the master showed on a device: its address, and its number, which grows with each show.
type shown struct {
	ID      int64  `json:"id"`
	Address string `json:"address"`
}

type screenShowIn struct {
	Project string `desc:"The module"`
	Screen  string `desc:"Its screen"`
	Record  int64  `opt:"" desc:"The record of a record's screen"`
	Tab     string `opt:"" desc:"The tab's title"`
}

// screenShow opens a module's screen on the device of the owner's last message of the topic the turn answers.
func (s *Service) screenShow(ctx context.Context, act registry.Actor, in screenShowIn) (any, error) {
	topic := int64(0)
	if act.Kind == registry.Master && act.Run == "" {
		topic = s.Topic(ctx, act.ProcessID)
	}
	if topic == 0 {
		return nil, registry.Refuse("only a turn of a chat topic shows the owner a screen")
	}
	p, err := access.ByName(ctx, s.St.Q, act, in.Project)
	if err != nil {
		return nil, err
	}
	m, err := docs.Manifest(ctx, s.St.Q, p)
	if err != nil {
		return nil, err
	}
	sc := m.Screen(in.Screen)
	switch {
	case sc == nil:
		return nil, registry.NotFound("module %s has no screen %q", p.Name, in.Screen)
	case sc.Record != "" && in.Record == 0:
		return nil, registry.Invalid("screen %s shows a record: give its record", sc.Name)
	case sc.Record == "" && in.Record != 0:
		return nil, registry.Invalid("screen %s shows no record", sc.Name)
	case in.Tab != "" && !slices.Contains(manifest.TabTitles(sc, false), in.Tab):
		return nil, registry.NotFound("screen %s has no tab %q", sc.Name, in.Tab)
	}
	device, err := s.St.Q.LastOwnerDevice(ctx, topic)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	if device == 0 {
		return nil, registry.Refuse("the owner's last message of the topic came from no device deck knows; give the address")
	}
	address := manifest.Address(p.Name, sc.Name, in.Record, in.Tab)
	s.shows.mu.Lock()
	if s.shows.of == nil {
		s.shows.of = map[int64]shown{}
	}
	s.shows.next++
	s.shows.of[device] = shown{ID: s.shows.next, Address: address}
	s.shows.mu.Unlock()
	s.Emit(events.Event{Workspace: act.Workspace, Topic: events.Shown})
	return map[string]any{"address": address}, nil
}

// shownGet is the newest screen the master showed on the caller's device; none is id 0.
func (s *Service) shownGet(_ context.Context, act registry.Actor, _ struct{}) (shown, error) {
	s.shows.mu.Lock()
	defer s.shows.mu.Unlock()
	if act.Device == 0 {
		return shown{}, nil
	}
	return s.shows.of[act.Device], nil
}

func (s *Service) showCommands() []*registry.Command {
	return []*registry.Command{
		registry.Def("screen_show", "Show a screen",
			"Opens a module's screen on the owner's device now.",
			[]string{registry.Master}, s.screenShow).Brings(registry.FromDeck).Stays(),
		registry.Read("shown_get", "Screen shown",
			"Gives the newest screen the master showed on this device.",
			registry.OwnerOnly, s.shownGet).Brings(registry.FromDeck).On(events.Shown),
	}
}
