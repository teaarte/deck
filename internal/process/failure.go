package process

// FailedRun is the open failure of a command, its newest failed run: Title is its command's, RecordTitle the title of
// its record, Retry whether the owner may run it again, Repeats how many open failures of the command it stands for.
type FailedRun struct {
	ID                                   int64
	Project, Command, Title, RecordTitle string
	Error, ErrorType, FinishedAt         string
	Retry                                bool
	Repeats                              int64
	// OnIt says a run of the master that took the failure works on it; SignIn that it waits for a sign-in instead.
	OnIt, SignIn bool
}
