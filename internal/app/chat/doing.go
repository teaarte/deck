package chat

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"deck2/internal/gateway"
	"deck2/internal/provider"
	"deck2/internal/registry"
)

// agentTools are what the agent's own tools and the tools of deck that are no command do, in a phrase, and the kind of work each is.
var agentTools = map[string][2]string{
	"Bash": {"runs a command", "work"}, "Read": {"reads a file", "read"}, "Grep": {"searches the files", "read"},
	"Glob": {"searches the files", "read"}, "Edit": {"edits a file", "write"}, "Write": {"writes a file", "write"},
	"NotebookEdit": {"edits a file", "write"}, "WebFetch": {"reads a page of the web", "search"},
	"WebSearch": {"searches the web", "search"}, "ToolSearch": {"looks for a tool", "read"}, "Skill": {"reads a skill", "read"},
	"Task": {"gives a part to a helper", "work"}, "Agent": {"gives a part to a helper", "work"}, "TodoWrite": {"plans the work", "work"},
	"AskUserQuestion": {"asks you", "work"}, gateway.AskTool: {"asks you", "work"}, gateway.SubmitTool: {"gives its result", "work"},
	"MultiEdit": {"edits a file", "write"}, "LS": {"reads a folder", "read"}, "BashOutput": {"reads what a command wrote", "read"},
	"KillShell": {"stops a command", "work"}, "ExitPlanMode": {"plans the work", "work"},
	"shell": {"runs a command", "work"}, "apply_patch": {"edits a file", "write"}, "web_search": {"searches the web", "search"},
	"imageGeneration": {"draws a picture", "draw"}, "imageView": {"looks at a picture", "read"},
	"collabAgentToolCall": {"gives a part to a helper", "work"},
}

var (
	searches = regexp.MustCompile(`(?i)web_?search|web_?fetch|browser|search`)
	draws    = regexp.MustCompile(`(?i)draw|cover|theme_image_set|image|model_call`)
)

// doing is what a call of a turn does in the owner's words, naming no command or tool, and the kind of work it is:
// read, search, draw, write or work.
func (s *Service) doing(ctx context.Context, workspace int64, title string, tr func(string) string) (string, string) {
	tool := strings.TrimPrefix(title, provider.Qualify(""))
	if t, ok := agentTools[tool]; ok {
		return tr(t[0]), t[1]
	}
	act := "work"
	switch {
	case searches.MatchString(tool):
		act = "search"
	case draws.MatchString(tool):
		act = "draw"
	}
	if server, _, ok := strings.Cut(strings.TrimPrefix(tool, "mcp__"), "__"); ok && strings.HasPrefix(tool, "mcp__") {
		return fmt.Sprintf(tr("uses a tool of %s"), server), act
	}
	name := registry.CommandName(tool)
	if name == "" {
		return tr("uses a tool"), act
	}
	c, err := s.Lookup(ctx, workspace, name)
	if err != nil || c.Title == "" {
		return tr("uses a tool"), act
	}
	if c.Readable && act == "work" {
		act = "read"
	}
	if c.ProjectID != 0 {
		return fmt.Sprintf(tr("calls «%s»"), c.Title), act
	}
	return fmt.Sprintf(tr("calls «%s»"), tr(c.Title)), act
}

// nowView is what a turn does now in the owner's words and the kind of work it is, which the mascot's pose shows.
type nowView struct {
	Text string `json:"text"`
	Act  string `json:"act"`
}

// nowOf is what a turn does by its lines: the call still going, else the first line it said last, else it thinks.
func nowOf(lines []map[string]any, tr func(string) string) nowView {
	ended := map[string]bool{}
	said := ""
	for _, l := range lines {
		id, _ := l["id"].(string)
		if status, _ := l["status"].(string); l["kind"] == "tool_update" && id != "" && status != "" {
			ended[id] = true
		}
		if text, _ := l["text"].(string); l["kind"] == "message" && strings.TrimSpace(text) != "" {
			first, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
			said = strings.TrimSpace(first)
		}
	}
	for i := len(lines) - 1; i >= 0; i-- {
		l := lines[i]
		if l["kind"] == "message" {
			break
		}
		id, _ := l["id"].(string)
		if doing, _ := l["doing"].(string); l["kind"] == "tool" && doing != "" && !(id != "" && ended[id]) {
			act, _ := l["act"].(string)
			return nowView{Text: doing, Act: act}
		}
		if l["kind"] == "tool" {
			break
		}
	}
	if said != "" {
		return nowView{Text: said, Act: "think"}
	}
	return nowView{Text: tr("thinks"), Act: "think"}
}
