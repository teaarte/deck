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
	"deck2/internal/provider"
	"deck2/internal/registry"
	"deck2/internal/store"
	"deck2/internal/store/db"
)

// Service keeps the work; the functions of providers say who exists and whether it is up.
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
	// Provider is a provider of a workspace by name, All every one that is on, Off why one takes no work.
	Provider func(ctx context.Context, workspace int64, name string) (provider.Provider, error)
	All      func(ctx context.Context, workspace int64) ([]provider.Provider, error)
	Off      func(ctx context.Context, workspace int64, name string) string
	// Up says a new start may pick a provider, Health is its health row, Exists says deck has it.
	Up     func(ctx context.Context, workspace int64, name string) bool
	Health func(ctx context.Context, workspace int64, name string) (db.Health, error)
	Exists func(ctx context.Context, workspace int64, name string) bool
	// Limited pauses a model on a usage limit it answered, ends in unix seconds or zero; retry says call it once more.
	Limited func(ctx context.Context, workspace int64, name string, ends int64, words string) (until time.Time, retry bool)
	// Answered hears that a model answered a call, which ends the streak of its limits.
	Answered func(ctx context.Context, workspace int64, name string, ok bool, ws []provider.Window)
	// Free says a model of the workspace costs nothing.
	Free func(ctx context.Context, workspace int64, name string) bool
	// Spare says a module may remove a model without the owner.
	Spare func(ctx context.Context, act registry.Actor, m db.Model) bool
	// Installed says deck finds the program of an ACP agent; Agents are the ACP agents, shipped and the owner's.
	Installed func(agent string) bool
	Agents    func(ctx context.Context) []string
	// Node carries the calls of a connection over the connection of the node that serves it; Online says the node
	// is connected.
	Node   func(device int64) http.RoundTripper
	Online func(device int64) bool
	// FolderNodes are the nodes that hold the folder of a project an agent command works in, and whether deck's
	// machine holds it too.
	FolderNodes func(ctx context.Context, projectID int64, f manifest.Folder) (nodes []string, deck bool, err error)
	// Tools are deck's commands a turn of an agent command of a project has as tools, with the approval.
	Tools func(ctx context.Context, p db.Project, cmd *manifest.Command) int
	// Go runs work beside the calls; false once deck stops.
	Go func(func(context.Context)) bool
	// Spend is what each model's calls of a period spent, as spend_list gives it by model.
	Spend func(ctx context.Context, act registry.Actor, period string) ([]Spent, error)

	// plain are the models whose API refused the reasoning an agent hands back, by address and model, while deck runs.
	plain sync.Map
	jobs  sync.Map
}

// Commands are the commands of the work: assignments, calls of models and speech to text.
func (s *Service) Commands() []*registry.Command {
	return slices.Concat(s.listCommands(), s.choiceCommands(), s.assignmentCommands(), s.replaceCommands(), s.callCommands(), s.transcribeCommands())
}

// plainOf is the flag of a model whose API takes no reasoning back, kept while deck runs.
func (s *Service) plainOf(key string) *atomic.Bool {
	v, _ := s.plain.LoadOrStore(key, &atomic.Bool{})
	return v.(*atomic.Bool)
}
