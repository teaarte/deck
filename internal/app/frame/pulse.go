package frame

import (
	"fmt"

	"deck2/internal/manifest"
	"deck2/internal/words"
	"deck2/master"
)

// pulse is what waits for the owner, runs and fails in the workspace, State which Today says first (asks, errors,
// talking, running or calm), and the first line of Today in the owner's language with the mark beside it.
type pulse struct {
	Asks    int64  `json:"asks"`
	Running int64  `json:"running"`
	Errors  int64  `json:"errors"`
	Failed  int64  `json:"failed"`
	Notes   int64  `json:"notes"`
	State   string `json:"state"`
	Line    string `json:"line"`
	// Mark is the icon of the line: hand-finger while decisions wait, alert-circle for failures alone, check else.
	Mark string `json:"mark"`
	// Opens says how many runs hold the network and a login now, and Hosts which, a line each.
	Opens string `json:"opens,omitempty"`
	Hosts string `json:"hosts,omitempty"`
}

// pulse is the attention in the words the client reads until it reads attention_get, with the first line of Today
// in the owner's language; a run that holds the network or a login is said beside it.
func (s *Service) pulse(a *attention, lang string) pulse {
	running := a.view.Chat + a.view.Working
	p := pulse{Asks: a.view.Asks, Running: running, Errors: int64(len(a.failing(true))), Failed: int64(len(a.failing(false))),
		Notes: a.view.Done}
	switch {
	case p.Asks > 0:
		p.State = "asks"
	case p.Errors > 0 || p.Failed > 0:
		p.State = "errors"
	case running > 0 && a.running()[master.Name] == running:
		p.State = "talking"
	case running > 0:
		p.State = "running"
	default:
		p.State = "calm"
	}
	ws := words.In(lang)
	firstLine(&p, ws)
	p.Opens, p.Hosts = holding(a.runs, func(str string, x ...any) string { return fmt.Sprintf(manifest.TrText(ws, str), x...) })
	return p
}

// firstLine says what Today does not show below it: the rest when decisions wait, the failures in the feed, or that
// all is well; failures are the failed runs not closed and the failing checks not read, both in the feed.
func firstLine(p *pulse, ws map[string]string) {
	tr := func(s string) string { return manifest.Tr(ws, s) }
	fails := p.Failed + p.Errors
	switch {
	case p.Asks > 0 && fails == 0:
		p.Line, p.Mark = tr("The rest goes by itself."), "hand-finger"
	case p.Asks > 0 && fails == 1:
		p.Line, p.Mark = tr("The rest goes by itself, but for one failure in the feed."), "hand-finger"
	case p.Asks > 0:
		p.Line, p.Mark = fmt.Sprintf(tr("The rest goes by itself, but for failures in the feed: %d."), fails), "hand-finger"
	case fails == 1:
		p.Line, p.Mark = tr("Nothing to decide. One failure is in the feed below."), "alert-circle"
	case fails > 1:
		p.Line, p.Mark = fmt.Sprintf(tr("Nothing to decide. Failures in the feed below: %d."), fails), "alert-circle"
	default:
		p.Line, p.Mark = tr("All is well: nothing to decide, no failures."), "check"
	}
}
