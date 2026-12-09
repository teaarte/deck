package access

import (
	"fmt"
	"time"

	"deck2/internal/registry"
	"deck2/internal/store"
	"deck2/internal/store/db"
)

// Left is the refusal of work on module p while the owner pauses it, nil when p is not paused. spec: CMD-021
func Left(p db.Project) error {
	if p.Paused == 0 {
		return nil
	}
	return registry.Refuse("%s", LeftText(p))
}

// LeftText is deck's phrase of the pause of module p to an agent.
func LeftText(p db.Project) string {
	return fmt.Sprintf("the owner paused module %s %s: it is left alone, and only the owner starts its work or changes it; "+
		"tell the owner, who resumes it", p.Name, Until(p.PausedUntil))
}

// Unpaused is Left for the master and an agent of another module; the owner and p's own runs pass. spec: CMD-021
func Unpaused(act registry.Actor, p db.Project) error {
	if act.Kind != registry.Master && act.Kind != registry.Agent || Own(act, p) {
		return nil
	}
	return Left(p)
}

// Until says when a pause ends: "until <time>", or "until the owner resumes it" for none.
func Until(at string) string {
	if at == "" {
		return "until the owner resumes it"
	}
	return "until " + at
}

// Term reads the end of a pause, a time after now in RFC 3339, as deck stores it; "" is no end.
func Term(until string, now time.Time) (string, error) {
	if until == "" {
		return "", nil
	}
	t, err := time.Parse(time.RFC3339, until)
	if err != nil {
		return "", registry.Invalid("until: a time in RFC 3339, such as 2026-12-31T18:00:00+01:00: %v", err)
	}
	if !t.After(now) {
		return "", registry.Invalid("until: %s has passed; give a later time, or none to pause until the owner resumes", until)
	}
	return store.Time(t), nil
}

// Lift refuses an actor but the owner the resume of a pause, or a new term of it, while it holds. spec: CMD-021
func Lift(act registry.Actor, what string, paused int64, term string, resume bool, until string) error {
	if paused == 0 || act.Kind == registry.Owner || !resume && until == term {
		return nil
	}
	return registry.Refuse("the owner paused %s %s: the owner resumes it or changes its term; tell the owner", what, Until(term))
}
