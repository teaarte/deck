package providers

import (
	"deck2/internal/provider"
	"deck2/internal/provider/acp"
	"deck2/internal/provider/claudecode"
	"deck2/internal/provider/codex"
	"deck2/internal/sandbox"
)

// Build are the built-in providers of the deck whose folder is home, in the boxes of sb: Claude Code first, then Codex.
func Build(home string, sb *sandbox.Sandbox) []provider.Provider {
	return []provider.Provider{claudecode.New(home, sb), codex.New(home, sb)}
}

// MemoryOff are the settings each agent turns its own memory off with, by the name the owner knows it by.
func MemoryOff() map[string][]string {
	return map[string][]string{"Claude Code": claudecode.MemoryOff, "Codex": codex.MemoryOff, "Goose": acp.MemoryOff}
}
