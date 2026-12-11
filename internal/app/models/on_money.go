package models

import (
	"context"
	"strings"

	"deck2/internal/modelproxy"
	"deck2/internal/store/db"
)

// costless says a model m on connection c costs nothing to call: free, or on the owner's hardware, never a CLI's login.
func costless(m db.Model, c db.Connection) bool {
	return c.Api != modelproxy.APICLI && (m.Free != 0 || c.Local != 0)
}

// OnMoney are the models a subject of money stands on now, read by q: an @role's for the module, the model, a
// connection's; free says which cost nothing (costless), as a call's hops do. spec: DGATE-029
func (s *Service) OnMoney(ctx context.Context, q *db.Queries, workspace, project int64, subject string) (names []string, free []bool, err error) {
	add := func(m db.Model, c db.Connection) {
		if c.Api != modelproxy.APICLI {
			names, free = append(names, m.Name), append(free, costless(m, c))
		}
	}
	if role, ok := strings.CutPrefix(subject, "@"); ok {
		assigned, err := Assigned(ctx, q, workspace, project, "", role)
		if err != nil {
			return nil, nil, err
		}
		for _, name := range assigned {
			if r, err := q.GetModel(ctx, db.GetModelParams{WorkspaceID: workspace, Name: name}); err == nil {
				add(r.Model, r.Connection)
			}
		}
		return names, free, nil
	}
	if r, err := q.GetModel(ctx, db.GetModelParams{WorkspaceID: workspace, Name: subject}); err == nil {
		add(r.Model, r.Connection)
		return names, free, nil
	}
	ms, err := q.ListModels(ctx, workspace)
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
