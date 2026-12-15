package providers

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"deck2/internal/health"
	"deck2/internal/provider"
)

// shownWorks is how many works an account's line names before it counts the rest.
const shownWorks = 3

// give fills in what works on an account, why none does, and the works its models fit by title and module, with the
// model each has now. spec: MDL-045
func give(a *provider.Account, mine []provider.Seat, jobs []provider.Job, tr func(string) string) {
	a.Works, a.Give, a.GiveGroups, a.GiveNotes = []string{}, []provider.Option{}, []string{}, []string{}
	var left []string
	for _, m := range mine {
		for _, p := range m.Places {
			if !slices.Contains(a.Works, p) {
				a.Works = append(a.Works, p)
			}
		}
		for _, l := range m.Left {
			if !slices.Contains(left, l) {
				left = append(left, l)
			}
		}
	}
	for _, j := range jobs {
		for _, m := range mine {
			if j.Now == m.Name || !slices.Contains(j.Fits, m.Name) {
				continue
			}
			label := j.Title
			if len(mine) > 1 {
				label += " · " + m.Label
			}
			now := tr("now: none")
			if j.Now != "" {
				now = fmt.Sprintf(tr("now: %s"), j.NowLabel)
			}
			a.Give = append(a.Give, provider.Option{Value: assignment(j, m.Name), Label: label})
			a.GiveGroups, a.GiveNotes = append(a.GiveGroups, j.Module), append(a.GiveNotes, now)
		}
	}
	a.Idle = idle(*a, len(mine), left, tr)
	a.Serves = a.Idle
	// A service named by the one work of deck it does says that work by its title alone.
	said := slices.DeleteFunc(slices.Clone(a.Works), func(w string) bool {
		return slices.ContainsFunc(jobs, func(j provider.Job) bool {
			return j.Project == "" && j.Title == a.Title && w == j.Module+" · "+j.Title
		})
	})
	if n := len(said); n > 0 {
		a.Serves = strings.Join(said[:min(n, shownWorks)], "; ")
		if n > shownWorks {
			a.Serves += " " + fmt.Sprintf(tr("and %d more"), n-shownWorks)
		}
	} else if len(a.Works) > 0 {
		a.Serves = ""
	}
}

// assignment is the value of deck.assignment_set's assignments that puts model first on the work of j.
func assignment(j provider.Job, model string) string {
	one := map[string]string{"role": j.Role, "model": model}
	if j.Project != "" {
		one["project"] = j.Project
	}
	if j.Command != "" {
		one["command"] = j.Command
	}
	b, _ := json.Marshal([]map[string]string{one})
	return string(b)
}

// idle says why an account takes no work and what to press; empty when some work goes to it.
func idle(a provider.Account, models int, left []string, tr func(string) string) string {
	switch {
	case len(a.Works) > 0:
		return ""
	case a.Type == "cli" && signedOut(a.Status):
		return tr("It takes no work until it is signed in: Sign in")
	case a.Status == health.Off:
		return tr("It takes no work while it is turned off: Enable")
	case a.Status == health.Missing:
		return tr("It takes no work: its program is not installed")
	case models == 0:
		return tr("It has no model yet: Add a model")
	case len(left) > 0:
		return fmt.Sprintf(tr("No work goes to it yet; %s"), left[0])
	case len(a.Give) > 0:
		return tr("No work goes to it yet: Give it work")
	}
	return tr("No module has work it can take")
}

// willWork says which modules will work on login of the CLI cli, by their right on it; empty to a reader not told.
func willWork(on provider.Ledger, cli, login, title string, tr func(string) string) string {
	if on.Holders == nil {
		return ""
	}
	if mods := on.Holders(cli, login); len(mods) > 0 {
		return fmt.Sprintf(tr("Modules that will work on it: %s"), strings.Join(mods, ", "))
	}
	return fmt.Sprintf(tr("No module will work on it: none declares the login of %s"), title)
}
