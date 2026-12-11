// Package models keeps who does what of the work of deck: the models assigned to each kind of work, where a call of a
// model goes and what it cost, the calls of models and speech to text.
package models

import (
	"context"
	"net/http"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"deck2/internal/files"
	"deck2/internal/home"
	"deck2/internal/manifest"
	"deck2/internal/money"
	"deck2/internal/process"
	"deck2/internal/provider"
	"deck2/internal/registry"
	"deck2/internal/store"
	"deck2/internal/store/db"
)

// Providers says who exists to do the work and whether it is up (providers.Service).
type Providers interface {
	// Provider is a provider of a workspace by name, on a node too; All every one that is on.
	Provider(ctx context.Context, workspace int64, name string) (provider.Provider, error)
	All(ctx context.Context, workspace int64) ([]provider.Provider, error)
	// Standing is the one rule of whether a new start or a call may take a provider: why not, until when.
	Standing(ctx context.Context, workspace int64, name string) process.Ready
	// Called hears a call of a model: an answer ends the streak of its limits; a limit pauses it, retry once more.
	Called(ctx context.Context, workspace int64, name string, limited bool, ends int64, words string) (until time.Time, retry bool)
	// Agents are the agents a model runs in, the built-in CLIs then the ACP agents, and those deck finds installed.
	Agents(ctx context.Context) (names []string, installed map[string]bool)
	// Check runs the self-check of a provider again.
	Check(name string)
}

// Service keeps the work; Providers says who exists and whether it is up.
// Rights is the one writer of deck's grant of money on free models.
type Rights interface {
	// GiveFree answers always on the print Free to needs of module p, with deck's line in the journal of its process.
	GiveFree(ctx context.Context, q *db.Queries, p db.Project, process int64, needs []registry.Need) error
}

type Service struct {
	St   *store.Store
	Home home.Layout
	// Hold keeps a snapshot from copying the base between the row of a file of a model and its blob, until its unlock.
	Hold func() func()
	// VideoPoll is how often a job of a video model is asked after, VideoCeiling how long deck waits for it.
	VideoPoll, VideoCeiling time.Duration
	// Key is the API key of a connection, "" for none.
	Key func(workspace int64, connection string) string
	// Resolve finds a file an input points to for a process of a project.
	Resolve func(ctx context.Context, project, process int64, ref string) (files.Ref, error)
	// Builtin are the providers deck was started with, the main one first.
	Builtin []provider.Provider
	// Providers says who exists to do the work and whether it is up.
	Providers Providers
	// Rights grants money on free models.
	Rights Rights
	// Node carries the calls of a connection over the connection of the node that serves it; Online says the node
	// is connected.
	Node   func(ctx context.Context, device int64) http.RoundTripper
	Online func(device int64) bool
	// FolderNodes are the nodes that hold the folder of a project an agent command works in, and whether deck's
	// machine holds it too.
	FolderNodes func(ctx context.Context, projectID int64, f manifest.Folder) (nodes []string, deck bool, err error)
	// Tools are deck's commands a turn of an agent command of a project has as tools, with the approval.
	Tools func(ctx context.Context, p db.Project, cmd *manifest.Command) int
	// Go runs work beside the calls; false once deck stops.
	Go func(func(context.Context)) bool
	// Spend is what each model's calls of a period spent, as spend_list gives it by model.
	Spend func(ctx context.Context, act registry.Actor, period string) ([]money.Spent, error)
	// Name is the one name of an account the owner reads; Accounts the owner's sign-ins from what a read listed.
	Name     func(ctx context.Context, workspace int64, account string) string
	Accounts func(ctx context.Context, act registry.Actor, conns []provider.Connection, agents []provider.Agent,
		on provider.Ledger) ([]provider.Account, []provider.AccountAdd)

	// plain are the models whose API refused the reasoning an agent hands back, by address and model, while deck runs.
	plain sync.Map
	jobs  sync.Map
}

// Commands are the commands of the work: assignments, calls of models and speech to text.
func (s *Service) Commands() []*registry.Command {
	return slices.Concat(s.listCommands(), s.modelCommands(), s.choiceCommands(), s.assignmentCommands(), s.replaceCommands(), s.callCommands(), s.transcribeCommands())
}

// plainOf is the flag of a model whose API takes no reasoning back, kept while deck runs.
func (s *Service) plainOf(key string) *atomic.Bool {
	v, _ := s.plain.LoadOrStore(key, &atomic.Bool{})
	return v.(*atomic.Bool)
}
