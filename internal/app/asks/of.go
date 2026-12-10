package asks

import (
	"context"
	"slices"

	"deck2/internal/ask"
	"deck2/internal/manifest"
	"deck2/internal/registry"
	"deck2/internal/store/db"
)

// Decision is what a process waits for the owner to decide, as asks_list gives it, with the buttons that decide it.
type Decision = askView

// Of are what the processes wait for the owner to decide but their questions, oldest first, each with its buttons;
// an answer steps its decision aside once it went, as on Today.
func (s *Service) Of(ctx context.Context, act registry.Actor, processes []int64, lang string) ([]Decision, error) {
	now := s.St.Now()
	return s.rows(ctx, act, lang, true, func(q db.Ask) bool {
		return q.Kind != ask.KindQuestion && slices.Contains(processes, q.ProcessID.Int64) && !aside(q, now)
	})
}

// buttons are those of a decision by its kind, the one place they are said for Today and the chat; every answer
// holds, so its decision steps aside from the press.
func buttons(r askView) []*manifest.Press {
	held := func(verb, answer string) *manifest.Press {
		a := button(r.ID, verb, answer)
		a.Hold = true
		return a
	}
	primary := func(a *manifest.Press) *manifest.Press {
		a.Primary = true
		return a
	}
	switch {
	case r.Expired:
		return []*manifest.Press{primary(held("deny", "deny"))}
	case r.Kind == ask.KindQuestion:
		a := primary(held("answer", ""))
		delete(a.Params, "answer")
		a.Input = "answer"
		return []*manifest.Press{a}
	case r.Kind == ask.KindCall:
		yes := primary(held("allow", "allow"))
		yes.Icon = "check"
		yes.Label = r.Allow
		no := held("deny", "deny")
		if r.Kept {
			no.Verb = "deny_kept"
		}
		out := []*manifest.Press{yes, no}
		var always *manifest.Press
		if r.Always != "" {
			always = held("allow_always", "allow_always")
			always.Label = r.Always
		}
		if always != nil && weighed(r) {
			// Always of a right of network, money or data stands beside Allow and No. spec: GATE-042
			out = append(out, always)
			always = nil
		}
		if r.Work != "" {
			work := held("allow_work", "allow_work")
			work.Label = r.Work
			out = append(out, work)
		}
		if always != nil {
			out = append(out, always)
		}
		because := held("deny_because", "deny")
		because.Input = "reason"
		out = append(out, because)
		for _, a := range out {
			a.Until = r.ExpiresAt
		}
		if r.Waits != "" && r.Project != "" && !weighed(r) {
			out = append(out, &manifest.Press{Verb: "rights", Screen: "settings", Project: r.Project, Params: map[string]any{"tab": "Rights"}})
		}
		return out
	case r.Kind == ask.KindSignIn && ask.Provider(db.Ask{Kind: r.Kind, Payload: string(r.Payload)}):
		return []*manifest.Press{primary(held("retry", "retry")), held("new_session", "new_session")}
	case r.Kind == ask.KindEnable:
		return enableButtons(r)
	case r.Kind == ask.KindUnknown:
		return []*manifest.Press{primary(held("retry", "retry")), held("mark_done", "done")}
	case r.Kind == ask.KindSignIn:
		pl, _ := ask.Decode[ask.SignIn](r.Payload)
		if pl.Site != "" {
			url := map[string]any{"url": "https://" + pl.Site}
			return []*manifest.Press{
				primary(manifest.Call("sign_in", registry.Deck("browser_login"), url)),
				manifest.Call("signed_in", registry.Deck("browser_login_finish"), url),
			}
		}
		return []*manifest.Press{primary(manifest.Call("sign_in", registry.Deck("oauth_start"), map[string]any{"tool": pl.Tool}))}
	}
	return []*manifest.Press{manifest.Open("cockpit", 0)}
}

// weighed says a call needs a right of network, money or data, whose request the owner reads in detail. spec: GATE-042
func weighed(r askView) bool {
	return r.frozen != nil && r.frozen.Need != nil && slices.Contains([]string{manifest.Network, manifest.Money, manifest.Data}, r.frozen.Need.Right)
}

// inView is how many of a decision's first buttons stand in view: Allow, No and Always for a weighed right, else two.
func inView(r askView) int {
	if r.Kind == ask.KindCall && weighed(r) && slices.ContainsFunc(r.Actions, func(a *manifest.Press) bool { return a.Verb == "allow_always" }) {
		return 3
	}
	return 2
}

// button calls ask_answer with an answer under a verb.
func button(id int64, verb, answer string) *manifest.Press {
	return manifest.Call(verb, registry.Deck("ask_answer"), map[string]any{"ask": id, "answer": answer})
}
