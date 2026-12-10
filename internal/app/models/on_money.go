package models

import (
	"context"
	"strings"

	"deck2/internal/modelproxy"
	"deck2/internal/store/db"
)

// OnMoney are the models a subject of money of a module stands on now, in order: those assigned to an @role for the
// module, the model, or a connection's; free says which cost nothing, free or local, as a call's hops do. spec: DGATE-029
func (s *Service) OnMoney(ctx context.Context, workspace, project int64, subject string) (names []string, free []bool, err error) {
	add := func(m db.Model, c db.Connection) {
		if c.Api != modelproxy.APICLI {
			names, free = append(names, m.Name), append(free, m.Free != 0 || c.Local != 0)
		}
	}
	if role, ok := strings.CutPrefix(subject, "@"); ok {
		assigned, err := Assigned(ctx, s.St.Q, workspace, project, "", role)
		if err != nil {
			return nil, nil, err
		}
		for _, name := range assigned {
			if r, err := s.St.Q.GetModel(ctx, db.GetModelParams{WorkspaceID: workspace, Name: name}); err == nil {
				add(r.Model, r.Connection)
			}
		}
		return names, free, nil
	}
	if r, err := s.St.Q.GetModel(ctx, db.GetModelParams{WorkspaceID: workspace, Name: subject}); err == nil {
		add(r.Model, r.Connection)
		return names, free, nil
	}
	ms, err := s.St.Q.ListModels(ctx, workspace)
	if err != nil {
		return nil, nil, err
	}
	for _, r := range ms {
		if r.Connection.Name == subject {
			add(r.Model, r.Connection)
		}
	}
	return names, free, nil
}
