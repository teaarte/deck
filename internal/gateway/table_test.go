package gateway

import "testing"

func Test_decide(t *testing.T) {
	declared := Facts{Needs: true, Declared: true}
	// A tool of the agent's provider as verdict gathers it: deck's to answer, a way out whose subject deck does not see.
	tool := Facts{Needs: true, Declared: true, Exit: true}
	with := func(f Facts, edit func(*Facts)) Facts {
		edit(&f)
		return f
	}
	for _, row := range []struct {
		facts Facts
		name  string
		does  string
		what  string
	}{
		{Facts{}, "in_deck", DoRun, "a call that needs no right"},
		{Facts{Owner: true, Needs: true}, "owner", DoRun, "the owner's own call"},
		{Facts{Owner: true, Needs: true, Answer: "no"}, "owner", DoRun, "the owner's call past a no of the module"},
		{Facts{Needs: true, Cleared: true}, "cleared", DoRun, "a call the owner's answer let through"},
		{Facts{Needs: true, Cleared: true, Draft: true}, "cleared", DoRun, "a draft's call the owner allowed"},
		{Facts{Needs: true, Refused: "bad input"}, "refused", DoRefuse, "the command refuses the input"},
		{Facts{Needs: true, Refused: "bad input", Answer: "always", Declared: true}, "refused", DoRefuse, "a refusal past always"},
		{Facts{Needs: true, Draft: true, Declared: true, Answer: "always"}, "draft", DoRefuse, "a draft holds no answer"},
		{Facts{Needs: true, Draft: true, Looks: true}, "draft_tool", DoAsk, "a tool of a draft asks"},
		{Facts{Needs: true, Draft: true, Looks: true, Pressed: true}, "draft_tool", DoAsk, "a press in a trial does not count"},
		{Facts{Needs: true}, "undeclared", DoRefuse, "a right the module did not declare"},
		{Facts{Needs: true, Answer: "always"}, "undeclared", DoRefuse, "always on an undeclared right"},
		{Facts{Needs: true, Pressed: true}, "undeclared", DoRefuse, "a press of an undeclared right"},
		{with(declared, func(f *Facts) { f.Answer = "no" }), "denied", DoRefuse, "the owner said no"},
		{with(declared, func(f *Facts) { f.Answer = "no"; f.Pressed = true }), "denied", DoRefuse, "a press past a no"},
		{with(declared, func(f *Facts) { f.Answer = "always" }), "always", DoRun, "always, not shown"},
		{with(declared, func(f *Facts) { f.Answer = "always"; f.Shown = true }), "always", DoShow, "always, shown after"},
		{with(declared, func(f *Facts) { f.Answer = "always"; f.Asked = true }), "ask", DoAsk, "always does not meet an asked need"},
		{with(declared, func(f *Facts) { f.Answer = Work }), "for_work", DoRun, "for the work of this process"},
		{with(declared, func(f *Facts) { f.Answer = Work; f.Shown = true }), "for_work", DoShow, "for the work, shown after"},
		{with(declared, func(f *Facts) { f.Answer = Work; f.Asked = true }), "ask", DoAsk, "for the work does not meet an asked need"},
		{with(declared, func(f *Facts) { f.Pressed = true; f.Shown = true }), "pressed", DoShow, "the owner's press named it"},
		{with(declared, func(f *Facts) { f.Pressed = true; f.Asked = true }), "ask", DoAsk, "a press does not meet an asked need"},
		{with(declared, func(f *Facts) { f.InForce = true }), "in_force", DoUnchanged, "what it makes is so already"},
		{with(declared, func(f *Facts) { f.InForce = true; f.Answer = "always" }), "always", DoRun, "always runs one in force"},
		{declared, "ask", DoAsk, "nothing answered: ask"},
		{with(declared, func(f *Facts) { f.Answer = "always"; f.Marked = true; f.Exit = true }), "marked", DoAsk, "always on a marked turn's way out"},
		{with(declared, func(f *Facts) { f.Answer = Work; f.Marked = true; f.Exit = true }), "marked", DoAsk, "for the work on a marked turn's way out"},
		{with(declared, func(f *Facts) { f.Answer = Work; f.Marked = true; f.Exit = true; f.Reads = true }), "reader", DoRun, "for the work lets a marked reader's pages go"},
		{with(declared, func(f *Facts) { f.Answer = "always"; f.Marked = true; f.Exit = true; f.Reads = true }), "marked", DoAsk, "always lets no marked reader's page go"},
		{with(declared, func(f *Facts) { f.Answer = Work; f.Marked = true; f.Exit = true; f.Reads = true; f.Asked = true }), "marked", DoAsk, "for the work does not meet a reader's asked need"},
		{with(declared, func(f *Facts) { f.Marked = true; f.Exit = true; f.Reads = true }), "ask", DoAsk, "a marked reader, nothing answered: ask"},
		{with(declared, func(f *Facts) { f.Answer = Work; f.Marked = true; f.Exit = true }), "marked", DoAsk, "a module's web-only agent is no reader: its pages ask"},
		{with(declared, func(f *Facts) { f.Answer = "always"; f.Marked = true }), "always", DoRun, "a marked turn reads what it names"},
		{with(declared, func(f *Facts) { f.Answer = "always"; f.Exit = true }), "always", DoRun, "a clean turn's way out, always"},
		{with(declared, func(f *Facts) { f.Pressed = true; f.Marked = true; f.Exit = true }), "pressed", DoRun, "the owner's press past the mark"},
		{with(declared, func(f *Facts) { f.Answer = "always"; f.Pressed = true; f.Marked = true; f.Exit = true }), "pressed", DoRun, "a press past the mark is taken, even under always"},
		{with(declared, func(f *Facts) { f.Answer = Work; f.Pressed = true; f.Marked = true; f.Exit = true; f.Shown = true }), "pressed", DoShow, "a press past the mark is taken, even for the work"},
		{with(declared, func(f *Facts) { f.Answer = "no"; f.Marked = true; f.Exit = true }), "denied", DoRefuse, "no stays no on a marked turn"},
		{with(declared, func(f *Facts) { f.Marked = true; f.Exit = true }), "ask", DoAsk, "a marked turn, nothing answered: ask"},
		{Facts{Needs: true, Cleared: true, Marked: true, Exit: true}, "cleared", DoRun, "the owner's once lets a marked call through"},
		{Facts{Marked: true}, "in_deck", DoRun, "a marked turn stays free in deck"},
		{Facts{Owner: true, Needs: true, Marked: true, Exit: true}, "owner", DoRun, "the owner is never marked"},
		{Facts{Marked: true, Instructs: true}, "instructs", DoAsk, "a marked turn rewrites an enabled module's instructions"},
		{Facts{Instructs: true}, "in_deck", DoRun, "a clean turn rewrites instructions in deck"},
		{Facts{Marked: true, Instructs: true, Cleared: true}, "cleared", DoRun, "the owner's yes to the change lets it through as the owner's"},
		{Facts{Marked: true, Instructs: true, Builds: true}, "builds", DoRun, "the owner's start of the work said yes to its module's changes"},
		{Facts{Marked: true, Instructs: true, Builds: true, Cleared: true}, "cleared", DoRun, "the owner's yes to the very change goes first"},
		{with(declared, func(f *Facts) { f.Answer = "always"; f.Marked = true; f.Exit = true; f.Builds = true }), "marked", DoAsk, "the yes to a module's changes lets no way out"},
		{Facts{Marked: true, Refused: "old text occurs twice"}, "refused", DoRefuse, "a change the command refuses is refused before anything is marked"},
		{Facts{Owner: true, Marked: true, Instructs: true}, "owner", DoRun, "the owner rewrites freely"},
		{with(declared, func(f *Facts) { f.Looks = true }), "ask", DoAsk, "a tool, nothing answered: ask"},
		{with(declared, func(f *Facts) { f.Answer = "always"; f.Over = true }), "over", DoAsk, "always past the cap of money per run"},
		{with(declared, func(f *Facts) { f.Answer = "always"; f.Over = true; f.Shown = true }), "over", DoAsk, "past the cap, shown or not"},
		{with(declared, func(f *Facts) { f.Answer = Work; f.Over = true }), "for_work", DoRun, "for the work of this process is no always: no cap"},
		{with(declared, func(f *Facts) { f.Answer = "always"; f.Over = true; f.Pressed = true; f.Unpressed = true }), "over", DoAsk, "a press stands for no money past the cap"},
		{with(declared, func(f *Facts) { f.Pressed = true; f.Unpressed = true; f.Shown = true }), "ask", DoAsk, "a press stands for no money, data, other module or keyed tool"},
		{with(declared, func(f *Facts) { f.Pressed = true; f.Unpressed = true; f.Exit = true }), "ask", DoAsk, "a press of a keyed tool asks, its values literal"},
		{with(declared, func(f *Facts) { f.Pressed = true; f.Unpressed = true; f.Answer = "always" }), "always", DoRun, "the owner's always stands where a press does not"},
		{with(declared, func(f *Facts) { f.Pressed = true; f.Unpressed = true; f.Answer = Work }), "for_work", DoRun, "the owner's yes for the work stands where a press does not"},
		{with(declared, func(f *Facts) { f.Pressed = true; f.Unpressed = true; f.Answer = "no" }), "denied", DoRefuse, "no stays no for a press of money"},
		{with(declared, func(f *Facts) { f.Pressed = true; f.Exit = true; f.FromRow = true; f.Shown = true }), "ask", DoAsk, "an outward call with an expression value from the row asks"},
		{with(declared, func(f *Facts) { f.Pressed = true; f.FromRow = true; f.Answer = "always"; f.Shown = true }), "always", DoShow, "always stands where a press with a value of the row does not"},
		{with(declared, func(f *Facts) {
			f.Pressed = true
			f.Exit = true
			f.FromRow = true
			f.Marked = true
			f.Answer = "always"
		}), "marked", DoAsk, "a value from the row on a marked turn's way out asks"},
		{with(declared, func(f *Facts) { f.Pressed = true; f.Exit = true; f.Shown = true }), "pressed", DoShow, "an outward call with the values its manifest writes goes by the press"},
		{with(declared, func(f *Facts) { f.Answer = "no"; f.Over = true }), "denied", DoRefuse, "no stays no past the cap"},
		{with(declared, func(f *Facts) { f.Over = true }), "ask", DoAsk, "past the cap, nothing answered: ask"},
		{Facts{Needs: true, Cleared: true, Declared: true, Answer: "always", Over: true}, "cleared", DoRun, "the owner's once lets a call past the cap through"},
		{with(declared, func(f *Facts) { f.Answer = "always"; f.Over = true; f.Marked = true; f.Exit = true }), "marked", DoAsk, "a marked turn past the cap asks for its mark"},
		{tool, "ask", DoAsk, "a tool of the provider, nothing answered: ask"},
		{with(tool, func(f *Facts) { f.Answer = Work }), "for_work", DoRun, "a tool of the provider for the work of the turn"},
		{with(tool, func(f *Facts) { f.Pressed = true }), "pressed", DoRun, "the owner's once to this very tool call"},
		{with(tool, func(f *Facts) { f.Answer = Work; f.Marked = true }), "marked", DoAsk, "for the work no more on a marked turn"},
		{with(tool, func(f *Facts) { f.Pressed = true; f.Marked = true }), "pressed", DoRun, "a once on a marked turn"},
		{with(tool, func(f *Facts) { f.Draft = true; f.Pressed = true }), "draft", DoRefuse, "a trial declines the provider's tools"},
		{Facts{Owner: true, Needs: true, Draft: true}, "owner", DoRun, "the owner's call of a draft's command through the one door"},
		{Facts{Owner: true, Needs: true, Declared: true, Over: true, Answer: "always"}, "owner", DoRun, "the owner's call past the cap of a run"},
		{Facts{Needs: true, Cleared: true, Declared: true, Answer: "no"}, "cleared", DoRun, "the owner's once to this very call past a kept no"},
		{Facts{Needs: true, Cleared: true, Draft: true}, "cleared", DoRun, "the owner's once to a tool call of a draft"},
	} {
		got := decide(row.facts)
		if got.Name != row.name || got.Does != row.does || got.Text == "" {
			t.Errorf("decide(%+v) = %s/%s, want %s/%s: %s", row.facts, got.Name, got.Does, row.name, row.does, row.what)
		}
	}
}
