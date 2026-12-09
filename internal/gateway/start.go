package gateway

import (
	"context"
	"fmt"
	"net/netip"
	"slices"
	"strings"
	"time"

	"deck2/internal/ask"
	"deck2/internal/docs"
	"deck2/internal/egress"
	"deck2/internal/manifest"
	"deck2/internal/registry"
	"deck2/internal/store"
	"deck2/internal/store/db"
)

// Start asks before a run starts for its CLI's login, then the network of who in one request, or gives the rights of
// this work; a login not given refuses the run; the runs of a trigger, shared, wait on one request of their module.
func (g *Gateway) Start(ctx context.Context, act registry.Actor, command string, m *manifest.Manifest, granted manifest.Grants, login, who string, shared bool) (int64, manifest.Grants, error) {
	var needs []registry.Need
	if login != "" {
		n, declared := m.LoginNeed(granted, g.cliOf(ctx, act.Workspace, login), login)
		if !declared {
			return 0, nil, registry.Refuse("module %s declares no subscription login of %s, so its agent does not start on it: it declares login in rights with why, and the owner gives it", projectOf(ctx, g, act), login)
		}
		needs = append(needs, n)
	}
	for _, d := range m.Rights {
		if d.Right == manifest.Network && d.Whom() == who {
			for _, s := range d.What {
				needs = append(needs, registry.Need{Right: manifest.Network, Who: who, Subject: s})
			}
		}
	}
	allows, err := g.allowsOf(ctx, act)
	if err != nil {
		return 0, nil, err
	}
	open, err := g.st.Q.ListAsksOfProcess(ctx, store.ID(act.ProcessID))
	if shared {
		open, err = g.st.Q.ListOpenProjectAsks(ctx, store.ID(act.ProjectID))
	}
	if err != nil {
		return 0, nil, err
	}
	var work manifest.Grants
	var missing []registry.Need
	moved := movedOf(ctx, m, granted, needs)
	for _, n := range needs {
		asked := slices.IndexFunc(open, func(a db.Ask) bool { return startOf(a, n) })
		held := m.Holds(granted, n) && !moved[n.Subject]
		if !held && slices.ContainsFunc(allows, func(a Allow) bool { return a.meets(n) }) {
			work = append(work, manifest.Grant{Right: n.Right, Who: manifest.WhomOf(n.Right, n.Who), Subject: n.Subject, Answer: manifest.Always})
			held = true
		}
		if held {
			// The answer that let this turn start is spent by it: its next resume does not tell it again.
			if asked >= 0 && open[asked].State != ask.StateOpen && !open[asked].DeliveredAt.Valid {
				g.delivered(ctx, open[asked].ID)
			}
			continue
		}
		switch {
		case granted.Denies(n) || act.Trial || asked >= 0 && open[asked].State != ask.StateOpen:
			if asked >= 0 {
				g.delivered(ctx, open[asked].ID)
			}
			if n.Right == manifest.Login {
				return 0, nil, registry.Refuse("the owner did not give %s the subscription login %s, so its agent does not start on it", projectOf(ctx, g, act), n.Subject)
			}
		case asked >= 0:
			return open[asked].ID, nil, nil
		default:
			missing = append(missing, n)
		}
	}
	if len(missing) > 0 {
		// The login goes in a request of its own, so a no to hosts is kept for them alone.
		if missing[0].Right == manifest.Login {
			missing = missing[:1]
		}
		if shared {
			return g.moduleRequest(ctx, act, command, missing, moved)
		}
		a, err := g.startRequest(ctx, act, command, missing)
		return a, nil, err
	}
	return 0, work, nil
}

// cliOf is the CLI a subscription login belongs to, as its connection names it; empty when none does.
func (g *Gateway) cliOf(ctx context.Context, workspace int64, login string) string {
	c, err := g.st.Q.GetConnection(ctx, db.GetConnectionParams{WorkspaceID: workspace, Name: login})
	if err != nil {
		return ""
	}
	return c.Agent
}

// movedOf are the network names of needs a grant holds that now resolve to a local address it does not keep: each
// asks the owner again. It resolves, so it runs outside any Tx.
func movedOf(ctx context.Context, m *manifest.Manifest, granted manifest.Grants, needs []registry.Need) map[string]bool {
	moved := map[string]bool{}
	for _, n := range needs {
		if n.Right != manifest.Network || !m.Holds(granted, n) {
			continue
		}
		var local []netip.Addr
		for _, p := range m.Policy(granted, n.Who).Granted {
			if p.Host == n.Subject {
				local = p.Local
			}
		}
		moved[n.Subject] = !egress.Kept(local, egress.Resolve(ctx, n.Subject))
	}
	return moved
}

// moduleRequest is the one open request of the module of act for needs that the runs of its triggers wait on: the
// one asked already, else a new one; no request when the owner answered each since, but for a name that moved.
func (g *Gateway) moduleRequest(ctx context.Context, act registry.Actor, command string, needs []registry.Need, moved map[string]bool) (int64, manifest.Grants, error) {
	module := act
	module.ProcessID = 0
	a, err := g.startRequest(ctx, module, command, needs, func(ctx context.Context, q *db.Queries, needs []registry.Need) ([]registry.Need, db.Ask, error) {
		open, err := q.ListOpenProjectAsks(ctx, store.ID(act.ProjectID))
		if err != nil {
			return nil, db.Ask{}, err
		}
		m, now, err := docs.Rights(ctx, q, act.ProjectID)
		if err != nil {
			return nil, db.Ask{}, err
		}
		needs = slices.DeleteFunc(needs, func(n registry.Need) bool { return m.Holds(now, n) && !moved[n.Subject] || now.Denies(n) })
		for _, n := range needs {
			if i := slices.IndexFunc(open, func(a db.Ask) bool { return startOf(a, n) }); i >= 0 {
				return nil, open[i], nil
			}
		}
		return needs, db.Ask{}, nil
	})
	return a, nil, err
}

// startOf says a request is the one of a run's start for need.
func startOf(a db.Ask, n registry.Need) bool {
	f, err := ask.Decode[Frozen](a.Payload)
	return err == nil && a.Kind == ask.KindCall && f.As == AsStart && slices.ContainsFunc(f.Needs(), func(o registry.Need) bool {
		return o.Right == n.Right && manifest.WhomOf(o.Right, o.Who) == manifest.WhomOf(n.Right, n.Who) && o.Subject == n.Subject
	})
}

// NeedsSay is what rights let a module do, a line for the rights of one kind and whom, and of a network for the
// names that lead into the local network apart; a name shows the addresses shown gives it.
func NeedsSay(needs []registry.Need, shown map[string][]string) []string {
	var lines []string
	for i := 0; i < len(needs); {
		n, subjects, local := needs[i], []string{}, []string{}
		inside := localShown(n, shown)
		for ; i < len(needs) && needs[i].Right == n.Right && manifest.WhomOf(needs[i].Right, needs[i].Who) == manifest.WhomOf(n.Right, n.Who) &&
			localShown(needs[i], shown) == inside; i++ {
			s := needs[i].Subject
			if a := addrPorts(shown[s]); len(a) > 0 {
				ips := make([]string, len(a))
				for j, ap := range a {
					ips[j] = ap.Addr().String()
				}
				s += " (" + strings.Join(ips, ", ") + ")"
			}
			if subjects = append(subjects, s); inside {
				local = append(local, s)
			}
		}
		lines = append(lines, manifest.Says(func(t string) string { return t }, n.Right, n.Who, subjects, local...))
	}
	return lines
}

// localShown says the addresses a request showed of a network name all lead into the local network.
func localShown(n registry.Need, shown map[string][]string) bool {
	a := addrPorts(shown[n.Subject])
	local, err := egress.LocalOf(a, a)
	return n.Right == manifest.Network && err == nil && len(local) > 0
}

// shownOf are the addresses each network name of needs resolves to now, as host:port; none of a name that does not
// resolve. It resolves, so it runs outside any Tx.
func shownOf(ctx context.Context, needs []registry.Need) map[string][]string {
	var out map[string][]string
	for _, n := range needs {
		if n.Right != manifest.Network {
			continue
		}
		for _, ap := range egress.Resolve(ctx, n.Subject) {
			if out == nil {
				out = map[string][]string{}
			}
			out[n.Subject] = append(out[n.Subject], ap.String())
		}
	}
	return out
}

// addrPorts are the addresses of a request's shown, those that read as host:port.
func addrPorts(ss []string) []netip.AddrPort {
	var out []netip.AddrPort
	for _, s := range ss {
		if ap, err := netip.ParseAddrPort(s); err == nil {
			out = append(out, ap)
		}
	}
	return out
}

// startText is the text of the request of a run's start for needs, a line for the rights of one kind.
func startText(command string, needs []registry.Need, shown map[string][]string) string {
	var lines []string
	for _, l := range NeedsSay(needs, shown) {
		lines = append(lines, fmt.Sprintf("%s wants to start: %s", command, l))
	}
	return strings.Join(lines, "\n")
}

// sides are the local addresses an always to a request keeps of each network name, by the addresses the owner saw and
// those it resolves to now; a name that moved since draws the request again and refuses the answer.
func (g *Gateway) sides(ctx context.Context, a db.Ask, f Frozen, answer string) (map[string][]netip.Addr, error) {
	if answer != AllowAlways || len(f.Shown) == 0 {
		return nil, nil
	}
	local := map[string][]netip.Addr{}
	var moved []string
	for _, n := range f.Needs() {
		shown, ok := f.Shown[n.Subject]
		if n.Right != manifest.Network || !ok {
			continue
		}
		l, err := egress.LocalOf(addrPorts(shown), egress.Resolve(ctx, n.Subject))
		if err != nil {
			moved = append(moved, fmt.Sprintf("%s: %v", n.Subject, err))
			continue
		}
		local[n.Subject] = l
	}
	if len(moved) == 0 {
		return local, nil
	}
	f.Shown = shownOf(ctx, f.Needs())
	text := a.Text
	if f.As == AsStart {
		text = startText(f.Call.Command, f.Needs(), f.Shown)
	}
	err := g.st.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
		_, err := q.SetAskCard(ctx, db.SetAskCardParams{Text: text, Payload: f.String(), ID: a.ID})
		return err
	})
	if err != nil {
		return nil, err
	}
	return nil, registry.Refuse("where a name leads changed since the request was drawn (%s), so deck kept no answer: it drew request %d again with where the name leads now, answer it again",
		strings.Join(moved, "; "), a.ID)
}

// needRequest is the open request for need of the process of act, else a new one: the owner's answer for its work
// or always lets its next call through.
func (g *Gateway) needRequest(ctx context.Context, act registry.Actor, command string, n registry.Need) (int64, error) {
	return g.startRequest(ctx, act, command, []registry.Need{n}, func(ctx context.Context, q *db.Queries, needs []registry.Need) ([]registry.Need, db.Ask, error) {
		asks, err := q.ListOpenProjectAsks(ctx, store.ID(act.ProjectID))
		if act.ProcessID != 0 {
			asks, err = q.ListOpenAsksOfProcess(ctx, act.ProcessID)
		}
		if i := slices.IndexFunc(asks, func(a db.Ask) bool { return startOf(a, n) }); err == nil && i >= 0 {
			return nil, asks[i], nil
		}
		return needs, db.Ask{}, err
	})
}

// unasked keeps in a Tx the needs of a request still to ask, or names the open request that asks them.
type unasked func(ctx context.Context, q *db.Queries, needs []registry.Need) ([]registry.Need, db.Ask, error)

// startRequest asks the owner in one request for the rights a run of the process of act needs before it starts.
// unasked, when given, keeps in the same Tx the needs still to ask, or names the open request that asks them.
func (g *Gateway) startRequest(ctx context.Context, act registry.Actor, command string, needs []registry.Need, unasked ...unasked) (int64, error) {
	shown := shownOf(ctx, needs)
	var expires time.Time
	if ttl := g.confirmTTL(ctx, act.Workspace); ttl > 0 {
		expires = g.st.Now().Add(ttl)
	}
	a, err := store.TxGet(g.st, ctx, func(ctx context.Context, q *db.Queries) (db.Ask, error) {
		for _, keep := range unasked {
			var open db.Ask
			var err error
			if needs, open, err = keep(ctx, q, needs); err != nil || open.ID != 0 || len(needs) == 0 {
				return open, err
			}
		}
		f := Freeze(act, command, []byte(`{}`))
		n := needs[0]
		f.As, f.Need, f.More, f.Offers = AsStart, &n, needs[1:], []string{manifest.Always, manifest.No}
		if act.ProcessID != 0 {
			f.Offers = append([]string{Work}, f.Offers...)
		}
		f, err := startMarked(ctx, q, f)
		if err != nil {
			return db.Ask{}, err
		}
		f.Reason = act.Why
		for _, n := range needs {
			if a, ok := shown[n.Subject]; ok && n.Right == manifest.Network {
				if f.Shown == nil {
					f.Shown = map[string][]string{}
				}
				f.Shown[n.Subject] = a
			}
		}
		return Hold(ctx, q, act, act.ProjectID, act.ProcessID, ask.KindCall, n.Right, startText(command, needs, f.Shown), f, expires, g.st.Now())
	})
	return a.ID, err
}

// startMarked is the request of a run's start as its run holds now: once and a kept no alone, with where the text
// came from, when the run holds text from outside deck.
func startMarked(ctx context.Context, q *db.Queries, f Frozen) (Frozen, error) {
	if f.As != AsStart || f.Who.Process == 0 {
		return f, nil
	}
	p, err := q.GetProcess(ctx, f.Who.Process)
	if err != nil || p.ReadUntrusted == "" {
		return f, err
	}
	f.marks(p)
	f.Offers = slices.DeleteFunc(slices.Clone(f.Offers), func(o string) bool { return o == Work || o == manifest.Always })
	return f, nil
}

// Fresh is a frozen call as the owner answers it now: the request of a run's start that its run holds text from
// outside since offers once alone.
func (g *Gateway) Fresh(ctx context.Context, f Frozen) (Frozen, error) {
	return startMarked(ctx, g.st.Q, f)
}

func projectOf(ctx context.Context, g *Gateway, act registry.Actor) string {
	return g.projectName(ctx, act.ProjectID)
}
