package process

import (
	"time"

	"deck2/internal/store/db"
)

// The kinds of a failure deck hands to the master: a process failed, a block of a screen failed, an answer of the
// owner a process did not act on, an incident around a process. spec: MOD-009
const (
	FailureFailed   = "failed"
	FailureScreen   = "screen"
	FailureUnheard  = "unheard"
	FailureIncident = "incident"
)

// Failure is the one event of a failure the master gets, the input of its command for it.
type Failure struct {
	Kind    string `json:"kind"`
	Process int64  `json:"process,omitempty"`
	Project string `json:"project"`
	Command string `json:"command,omitempty"`
	Screen  string `json:"screen,omitempty"`
	Type    string `json:"type,omitempty"`
	Text    string `json:"text,omitempty"`
	// ProjectID is the project the failure is of; Trial, that it is of a trial process, which nobody is told of.
	ProjectID int64 `json:"-"`
	Trial     bool  `json:"-"`
}

// FailureOf is a failure of a kind and type of process p.
func FailureOf(p db.Process, kind, typ, text string) Failure {
	return Failure{Kind: kind, Process: p.ID, Command: p.Command, Type: typ, Text: text, ProjectID: p.ProjectID, Trial: p.Trial == 1}
}

// Incidents are what deck notices went wrong around a process, the types of a failure of kind incident; deck mends
// none itself.
const (
	// IncidentRunning is a process that handed in its result and still runs SubmittedLinger later.
	IncidentRunning = "result_running"
	// IncidentNotDone is a process that handed in a result and closed other than done.
	IncidentNotDone = "result_not_done"
	// IncidentAfter is a step after a process that did not start.
	IncidentAfter = "after_not_started"
	// IncidentEmpty is a command a cron trigger starts whose last EmptyRuns runs in a row ended empty.
	IncidentEmpty = "runs_empty"
)

// EmptyRuns is how many empty runs in a row of a scheduled command are an incident; EmptyRunsOften, when its schedule
// runs hourly or more often. spec: MST-026
const EmptyRuns, EmptyRunsOften = 7, 3

// SubmittedLinger is how long a process may run after it handed in its result before it is an incident.
const SubmittedLinger = 10 * time.Minute
