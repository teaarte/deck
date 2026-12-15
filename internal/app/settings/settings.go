// Package settings holds the commands of the settings the owner changes on the General tab and of the mascot;
// internal/settings reads them.
package settings

import (
	"context"
	"strings"
	"time"

	"deck2/internal/events"
	"deck2/internal/home"
	"deck2/internal/manifest"
	"deck2/internal/registry"
	"deck2/internal/settings"
	"deck2/internal/store"
	"deck2/internal/store/db"
)

// Service holds the commands of the settings; DefaultTTL is deck's own wait of a confirmation, Wake lets turns
// waiting for a slot go on once there are more.
type Service struct {
	St         *store.Store
	DefaultTTL time.Duration
	Wake       func(ctx context.Context)
	// Rezone moves the schedules of a workspace to the zone the owner set.
	Rezone func(ctx context.Context, workspace int64) error
	// Home and Pictures read and keep the frames of the mascot.
	Home     home.Layout
	Pictures Pictures
}

type settingSetIn struct {
	Name  string `desc:"The setting to change"`
	Value string `desc:"Its new value; for a module's budget, empty takes it off"`
	// spec: OPS-018, MDL-051
	Project string `type:"project" opt:"" desc:"A module whose daily budget this is; the workspace's without one"`
}

func (s *Service) settingsSet(ctx context.Context, act registry.Actor, in settingSetIn) (any, error) {
	if in.Project != "" {
		return s.budgetSet(ctx, act, in)
	}
	if settings.Budgets(in.Name) {
		return nil, registry.Invalid("%s is a daily budget of a module: give the module as project", in.Name)
	}
	v, err := settings.Value(in.Name, in.Value)
	if err != nil {
		return nil, err
	}
	err = s.St.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
		return settings.Set(ctx, q, act.Workspace, in.Name, v)
	})
	if err != nil {
		return nil, err
	}
	if in.Name == "agent_limit" {
		s.Wake(ctx)
	}
	if in.Name == "time_zone" {
		if err := s.Rezone(ctx, act.Workspace); err != nil {
			return nil, err
		}
	}
	return s.settingsList(ctx, act, settingsListIn{})
}

// budgetSet sets a module's daily budget, or takes it off by an empty value, and wakes the turns it may hold no more.
// spec: OPS-018, MDL-051
func (s *Service) budgetSet(ctx context.Context, act registry.Actor, in settingSetIn) (any, error) {
	if settings.Term(in.Name) {
		return nil, registry.Invalid("%s is a term of keeping of every module: set it without a module", in.Name)
	}
	if !settings.Budgets(in.Name) {
		return nil, registry.Invalid("a module sets only its daily budgets, not %s", in.Name)
	}
	p, err := s.St.Q.GetProjectByName(ctx, db.GetProjectByNameParams{WorkspaceID: act.Workspace, Name: in.Project})
	if err != nil {
		return nil, registry.NotFound("no module %q", in.Project)
	}
	v := ""
	if strings.TrimSpace(in.Value) != "" {
		if v, err = settings.Value(in.Name, in.Value); err != nil {
			return nil, err
		}
	}
	if err := s.St.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
		return settings.SetOf(ctx, q, act.Workspace, p.ID, in.Name, v)
	}); err != nil {
		return nil, err
	}
	s.Wake(ctx)
	return s.settingsList(ctx, act, settingsListIn{Project: in.Project})
}

type budgetAddIn struct {
	Project string `type:"project" desc:"The module that may spend one more daily budget today"`
}

// budgetAdd gives a module one more daily budget for today and wakes the turns its budget held. spec: MDL-051
func (s *Service) budgetAdd(ctx context.Context, act registry.Actor, in budgetAddIn) (any, error) {
	p, err := s.St.Q.GetProjectByName(ctx, db.GetProjectByNameParams{WorkspaceID: act.Workspace, Name: in.Project})
	if err != nil {
		return nil, registry.NotFound("no module %q", in.Project)
	}
	if tokens, usd := settings.Budget(ctx, s.St.Q, act.Workspace, p.ID); tokens == 0 && usd == 0 {
		return nil, registry.Invalid("module %s has no daily budget; setting_set with the module sets one", in.Project)
	}
	now := s.St.Now().In(settings.Zone(ctx, s.St.Q, act.Workspace))
	if err := s.St.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
		return settings.AddBudget(ctx, q, act.Workspace, p.ID, now.Format(time.DateOnly))
	}); err != nil {
		return nil, err
	}
	s.Wake(ctx)
	return s.settingsList(ctx, act, settingsListIn{Project: in.Project})
}

type settingsListIn struct {
	Lang string `opt:"" desc:"Language of the titles, such as ru; English without one"`
	// spec: MDL-051
	Project string `type:"project" opt:"" desc:"A module, for its daily budgets"`
}

func (s *Service) settingsList(ctx context.Context, act registry.Actor, in settingsListIn) ([]settings.View, error) {
	if in.Project != "" {
		p, err := s.St.Q.GetProjectByName(ctx, db.GetProjectByNameParams{WorkspaceID: act.Workspace, Name: in.Project})
		if err != nil {
			return nil, registry.NotFound("no module %q", in.Project)
		}
		return settings.ListOf(ctx, s.St.Q, act.Workspace, p.ID, registry.Lang(ctx)), nil
	}
	return settings.List(ctx, s.St.Q, act.Workspace, s.DefaultTTL, registry.Lang(ctx)), nil
}

type lookSetIn struct {
	Name  string `desc:"The part of the look to change"`
	Value string `desc:"Its new value, one of the options look_list gives"`
}

// lookSet changes a part of the look of the device the call came from. spec: SCR-028
func (s *Service) lookSet(ctx context.Context, act registry.Actor, in lookSetIn) (any, error) {
	if act.Device == 0 {
		return nil, registry.Refuse("the look is kept for each device, and this call comes from none")
	}
	if err := s.St.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
		return settings.SetLook(ctx, q, act.Workspace, act.Device, in.Name, in.Value)
	}); err != nil {
		return nil, err
	}
	return s.lookList(ctx, act, struct{}{})
}

// lookPart is a part of the look; Keep, on a part the device has not set, keeps a value the device brings on deck.
type lookPart struct {
	settings.LookView
	Keep *manifest.Press `json:"keep,omitempty"`
}

// lookList is the language of the workspace and the look of the device the call came from. spec: SCR-028
func (s *Service) lookList(ctx context.Context, act registry.Actor, _ struct{}) ([]lookPart, error) {
	var out []lookPart
	for _, v := range settings.Look(ctx, s.St.Q, act.Workspace, act.Device, registry.Lang(ctx)) {
		p := lookPart{LookView: v}
		if !v.Own && v.Name != "language" {
			p.Keep = manifest.Answer("save", registry.Deck("look_set"), "value", map[string]any{"name": v.Name})
		}
		out = append(out, p)
	}
	return out, nil
}

// Commands are the commands of settings.
func (s *Service) Commands() []*registry.Command {
	return append(s.mascotCommands(),
		registry.Read("settings_list", "Settings",
			"Lists the settings of the workspace with their values and defaults.",
			registry.OwnerSide, s.settingsList).Brief("name", "title", "value").Brings(registry.FromDeck).On(events.Settings),
		registry.Def("setting_set", "Change setting",
			"Sets one setting of the workspace to a value.",
			registry.OwnerOnly, s.settingsSet).Stays().
			Enum("name", settings.Names()...),
		registry.Read("look_list", "Look",
			"Lists the language of the workspace and the look of the device the call comes from (color scheme, accent, density, font size, mascot, animations), each with its value and options; own marks a part the device set.",
			registry.OwnerOnly, s.lookList).Brief("name", "value").Brings(registry.FromDeck).On(events.Settings),
		registry.Def("look_set", "Change the look",
			"Sets one part of the look of the device the call comes from to one of its options.",
			registry.OwnerOnly, s.lookSet).Stays().
			Enum("name", settings.LookNames()...),
		registry.Def("budget_add", "Add for today",
			"Lets a module that spent its daily budget spend one more today; its held work goes on.",
			registry.OwnerOnly, s.budgetAdd).Stays(),
	)
}
