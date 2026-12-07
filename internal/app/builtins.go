package app

import (
	"context"
	"encoding/json"

	"deck2/internal/app/screens"
	"deck2/internal/events"
	"deck2/internal/manifest"
	"deck2/internal/registry"
)

// addBuiltins builds deck's commands once, declares their reads, registers them and fills a.Deck: the reads and the
// screens deck ships, checked against them.
func (a *App) addBuiltins() {
	cs := a.builtins()
	a.Registry.Declare(cs, events.Topics)
	for _, c := range cs {
		a.Registry.Add(c)
	}
	*a.Deck = manifest.DeckOf(a.Registry.Reads())
	if err := screens.Ship(a.Deck); err != nil {
		panic(err)
	}
}

// builtins are deck's own commands.
func (a *App) builtins() []*registry.Command {
	var out []*registry.Command
	for _, cs := range [][]*registry.Command{a.Answers.Commands(), a.Health.Commands(), a.Signins.Commands(), a.Chats.Commands(),
		a.Documents.Commands(), a.Feed.Commands(), a.Folders.Commands(), a.Projects.Commands(), a.Rights.Commands(), a.Modules.Commands(),
		a.Journal.Commands(),
		a.Processes.Commands(), a.Providers.Commands(), a.Models.Commands(), a.Web.Commands(), a.Records.Commands(),
		a.Screens.Commands(), a.Frame.Commands(), a.Secrets.Commands(), a.Settings.Commands(), a.Snapshots.Commands(), a.Themes.Commands(),
		a.Owners.Commands(), a.Triggers.Commands(), a.Files.Commands(), a.Shots.Commands(), a.Updates.Commands(), a.Use.Commands(), a.Cfg.Commands} {
		out = append(out, cs...)
	}
	return append(out, registry.Read("manifest_format_get", "Manifest format", "Returns the JSON Schema of project manifests.", registry.Everyone,
		func(context.Context, registry.Actor, struct{}) (json.RawMessage, error) {
			return json.RawMessage(manifest.Taught), nil
		}).Brings(registry.FromDeck).On(registry.Static))
}
