// Package settings holds the commands of the settings the owner changes on the General tab and of the mascot;
// internal/settings reads them.
package settings

import (
	"context"
	"strings"
	"time"

	"deck2/internal/events"
	"deck2/internal/home"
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
	Value string `desc:"Its new value; for a module, empty takes it back to the workspace's"`
	// spec: OPS-018
	Project string `type:"project" opt:"" desc:"A module whose own term of keeping this is; the workspace's without one"`
}

func (s *Service) settingsSet(ctx context.Context, act registry.Actor, in settingSetIn) (any, error) {
	if in.Project != "" {
		return s.moduleTermSet(ctx, act, in)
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

// moduleTermSet sets a module's own term of keeping, or takes it back to the workspace's by an empty value.
func (s *Service) moduleTermSet(ctx context.Context, act registry.Actor, in settingSetIn) (any, error) {
	if !settings.Keeps(in.Name) {
		return nil, registry.Invalid("a module sets only its terms of keeping, not %s", in.Name)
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
	return s.settingsList(ctx, act, settingsListIn{Project: in.Project})
}

type settingsListIn struct {
	Lang string `opt:"" desc:"Language of the titles, such as ru; English without one"`
	// spec: OPS-018
	Project string `type:"project" opt:"" desc:"A module, for its terms of keeping"`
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
	)
}
