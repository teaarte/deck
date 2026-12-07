package frame

// pulse is what waits for the owner and fails in the workspace, as the counts of the frame show them beside a title.
type pulse struct {
	Asks   int64 `json:"asks"`
	Errors int64 `json:"errors"`
	Failed int64 `json:"failed"`
	Notes  int64 `json:"notes"`
}

// pulse is the counts of the attention the frame shows: what waits, the failing checks, the failed runs and the notes.
func (s *Service) pulse(a *attention) pulse {
	return pulse{Asks: a.view.Asks, Errors: int64(len(a.failing(true))), Failed: int64(len(a.failing(false))), Notes: a.view.Done}
}
