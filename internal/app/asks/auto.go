package asks

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"deck2/internal/events"
	"deck2/internal/manifest"
	"deck2/internal/registry"
	"deck2/internal/settings"
	"deck2/internal/store"
	"deck2/internal/store/db"
	"deck2/internal/words"
)

type autoModeSetIn struct {
	On    bool  `desc:"Turn auto mode on, or off"`
	Hours int64 `opt:"" desc:"Hours auto mode stays on; until the owner turns it off without one"`
}

// autoModeSet turns auto mode of the workspace on, for a term or until off, or off. spec: GATE-041
func (s *Service) autoModeSet(ctx context.Context, act registry.Actor, in autoModeSetIn) (any, error) {
	if in.Hours < 0 || in.Hours > 24*30 {
		return nil, registry.Invalid("hours go from 1 to %d, or none for until you turn it off", 24*30)
	}
	var until time.Time
	if in.On && in.Hours > 0 {
		until = s.St.Now().Add(time.Duration(in.Hours) * time.Hour)
	}
	err := s.St.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
		return settings.SetAuto(ctx, q, act.Workspace, in.On, until)
	})
	if err != nil {
		return nil, err
	}
	params, _ := json.Marshal(in)
	return registry.Result{Data: map[string]any{"on": in.On, "until": stamp(until)}, Line: &registry.Line{Params: string(params)}}, nil
}

// autoMode is auto mode of the workspace while it is on: its line in the owner's language and when it ends.
type autoMode struct {
	Line  string `json:"line"`
	Until string `json:"until"`
}

type autoModeView struct {
	Items []autoMode `json:"items"`
}

// autoModeGet is auto mode of the workspace, one item while it is on and none while it is off.
func (s *Service) autoModeGet(ctx context.Context, act registry.Actor, _ struct{}) (autoModeView, error) {
	out := autoModeView{Items: []autoMode{}}
	until, on := settings.Auto(ctx, s.St.Q, act.Workspace, s.St.Now())
	if !on {
		return out, nil
	}
	ws := words.In(registry.Lang(ctx))
	line := manifest.TrText(ws, "Auto mode is on until you turn it off: deck says yes by itself to what it can take back")
	if !until.IsZero() {
		at := until.In(settings.Zone(ctx, s.St.Q, act.Workspace)).Format("2006-01-02 15:04")
		line = fmt.Sprintf(manifest.TrText(ws, "Auto mode is on until %s: deck says yes by itself to what it can take back"), at)
	}
	return autoModeView{Items: []autoMode{{Line: line, Until: stamp(until)}}}, nil
}

// stamp is a time as deck stores it, empty for none.
func stamp(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return store.Time(t)
}

func (s *Service) autoCommands() []*registry.Command {
	return []*registry.Command{
		registry.Def("auto_mode_set", "Auto mode",
			"Turns auto mode of the workspace on, for some hours or until turned off, or off. While it is on, deck says yes once by itself to a request whose change stays in deck and can be taken back, a save of a module's instruction widening no right among them, each a line of Done without you with its undo; what a turn that read text from outside saves keeps its mark. A way out of any turn, money, a right, a secret, a delete, a sign-in, a question and a module to enable still wait for the owner. Turning it on takes the owner's fresh passkey.",
			registry.OwnerOnly, s.autoModeSet).Stays().NoTokens().Fresh(func(_ context.Context, _ registry.Actor, input json.RawMessage) (bool, error) {
			var in autoModeSetIn
			return json.Unmarshal(input, &in) != nil || in.On, nil
		}),
		registry.Read("auto_mode_get", "Auto mode",
			"Gives auto mode of the workspace: one item with its line and when it ends (empty: until turned off) while it is on, none while it is off.",
			registry.OwnerSide, s.autoModeGet).Untooled().On(events.Settings),
	}
}
