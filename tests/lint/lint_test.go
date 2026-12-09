package lint

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"deck2/internal/lint"
)

func TestRepositoryPassesChecks(t *testing.T) {
	vs, err := lint.Check("../..")
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range vs {
		t.Error(v)
	}
}

func TestChecksCatchViolations(t *testing.T) {
	vs, err := lint.Check("testdata/bad")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, v := range vs {
		got = append(got, v.String())
	}
	all := strings.Join(got, "\n")
	for _, want := range []string{
		"core.go:3: comment block of 3 lines",
		`core.go:8: requirement reference "FR-12"`,
		`core.go:11: vertical name "vacanc"`,
		`core.go:13: reasoning word "We"`,
		`core.go:25: requirement reference "R12"`,
		`core.go:28: requirement reference "NFR-3"`,
		"web/app.ts:1: comment block of 3 lines",
		"web/index.html:3: comment block of 3 lines",
		`web/index.html:4: vertical name "vacanc"`,
		"internal/store/db/q.sql.go:6: a parameter of sqlc without a type",
		"sql/q.sql:3: comment block of 3 lines",
		"script.py:8: comment block of 3 lines",
		`schemas/manifest.json:1: vertical name "forecast"`,
		`skills/notes/SKILL.md:5: vertical name "mailbox"`,
		`starters/demo/prompt.md:1: vertical name "Brier"`,
	} {
		if !strings.Contains(all, want) {
			t.Errorf("missing violation %q in:\n%s", want, all)
		}
	}
	if len(vs) != 15 {
		t.Errorf("want exactly 15 violations, got %d:\n%s", len(vs), all)
	}
}

func TestRepositoryKeepsTheRulesOfGo(t *testing.T) {
	vs, err := lint.Rules("../..")
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range vs {
		t.Error(v)
	}
}

func TestRulesOfGoCatchViolations(t *testing.T) {
	vs, err := lint.Rules("testdata/rules")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, v := range vs {
		got = append(got, v.String())
	}
	all := strings.Join(got, "\n")
	for _, not := range []string{"internal/app/z/z.go:10:", "internal/app/z/z.go:11:", "internal/app/z/z.go:14:", "internal/tools/t.go:18:", "internal/app/y/y.go:10:", "internal/app/y/y.go:11:", "q.sql:6:", "00099_x.sql:3:",
		"internal/app/w/w.go:7:", "internal/app/w/w.go:8:", "internal/sandbox/s_linux.go", "internal/app/v/v_darwin_test.go", "internal/app/v/tail.go", "internal/egress/look.go",
		"internal/app/u/u.go:4:", "internal/app/u/u.go:6:", "internal/app/u/u.go:7:", "internal/app/u/u.go:8:", "internal/manifest/m.go",
		"internal/screen/data.go:11:", "internal/screen/data.go:12:", "internal/screen/data.go:13:",
		"internal/app/s/s.go:6:", "internal/app/s/s.go:7:", "internal/app/s/s.go:8:"} {
		if strings.Contains(all, not) {
			t.Errorf("a line that breaks no rule is taken for a violation: %s in:\n%s", not, all)
		}
	}
	for _, want := range []string{
		"internal/app/x/x.go:8: the wall clock",
		"internal/app/x/x.go:9: a bare go statement",
		"internal/app/x/x.go:10: the wall clock",
		"internal/app/x/kept.go:7: the wall clock",
		"internal/tools/t.go:6: a process started or a program looked up outside the sandbox",
		"internal/tools/t.go:14: a process started or a program looked up outside the sandbox",
		"internal/tools/t.go:9: an HTTP client or transport built outside internal/egress",
		"internal/tools/t.go:10: a file written by hand",
		"internal/tools/t.go:11: the environment of deck read outside cmd/deck",
		"internal/tools/t.go:15: a file opened by its path outside home",
		"internal/tools/t.go:16: a file opened by its path outside home",
		"internal/tools/t.go:17: a file opened by its path outside home",
		"internal/tools/t.go:13: an HTTP client or transport built outside internal/egress",
		"cmd/deck/look.go:8: a name looked up outside internal/egress",
		"cmd/deck/look.go:9: a name looked up outside internal/egress",
		"cmd/deck/look.go:10: a name looked up outside internal/egress",
		"internal/app/y/y.go:6: a topic of events written out",
		"internal/app/y/y.go:7: a topic of events written out",
		"internal/app/y/y.go:8: a topic of events written out",
		"internal/app/y/y.go:9: a topic of events written out",
		"internal/app/w/w.go:5: a refusal built by hand or read by its kind",
		"internal/app/w/w.go:6: a refusal built by hand or read by its kind",
		"internal/app/z/z.go:4: the error of a transaction thrown away",
		"internal/app/z/z.go:5: the error of a transaction thrown away",
		"internal/app/z/z.go:6: the error of a transaction thrown away",
		"internal/app/z/z.go:7: the error of a transaction thrown away",
		"internal/app/z/z.go:8: the error of a transaction thrown away",
		"internal/app/z/z.go:9: the error of a transaction thrown away",
		// spec: OPS-003
		"internal/app/v/v_linux.go:1: the OS named outside its adapters",
		"internal/app/v/v_linux.go:5: the OS named outside its adapters",
		"internal/app/v/tag.go:1: the OS named outside its adapters",
		"internal/app/u/u.go:3: a button built as a map with the key \"verb\"",
		"internal/app/u/u.go:5: a button built as a map with the key \"verb\"",
		"internal/screen/data.go:6: a block's data built as a map literal",
		"internal/screen/data.go:7: a block's data built as a map literal",
		"internal/screen/data.go:8: a block's data built as a map literal",
		"internal/screen/data.go:9: a block's data built as a map literal",
		"internal/screen/data.go:10: a block's data built as a map literal",
		// spec: CMD-033
		"internal/app/s/s.go:5: a list read a process may call without its brief rows",
		"internal/app/s/s.go:9: a list read a process may call without its brief rows",
		"internal/store/queries/q.sql:2: 'now' outside the DEFAULT of a column",
		"internal/store/migrations/00099_x.sql:5: 'now' outside the DEFAULT of a column",
	} {
		if !strings.Contains(all, want) {
			t.Errorf("missing violation %q in:\n%s", want, all)
		}
	}

	// An exception names its symbol: a line put above it moves nothing, and one whose symbol is gone is said.
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS("testdata/rules")); err != nil {
		t.Fatal(err)
	}
	kept := filepath.Join(root, "internal", "app", "x", "kept.go")
	src, err := os.ReadFile(kept)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(kept, []byte(strings.Replace(string(src), "package x\n", "package x\n\n// A line above.\n", 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	vs, err = lint.RulesOf(root, map[string][]string{"now": {"internal/app/x/kept.go#S.tick", "internal/app/x/kept.go#gone"}})
	if err != nil {
		t.Fatal(err)
	}
	got = nil
	for _, v := range vs {
		if v.File == "internal/app/x/kept.go" {
			got = append(got, v.String())
		}
	}
	want := `internal/app/x/kept.go:1: an exception of rule "now" whose symbol is gone: take it out of the list`
	if len(got) != 1 || got[0] != want {
		t.Errorf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), want)
	}
}

func TestRepositoryKeepsTheRulesOfTests(t *testing.T) {
	vs, err := lint.Tests("../..")
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range vs {
		t.Error(v)
	}
}

func TestRulesOfTestsCatchViolations(t *testing.T) {
	vs, err := lint.Tests("testdata/tests")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, v := range vs {
		got = append(got, v.String())
	}
	all := strings.Join(got, "\n")
	for _, want := range []string{
		"tests/scenarios/loose_test.go:1: a scenario outside the package of its area",
		"tests/scenarios/runs/stray_test.go:1: a file of scenarios is named runs_<topic>_test.go",
		"tests/scenarios/runs/runs_bad_test.go:4: the version of the manifest format as a literal",
		"tests/scenarios/runs/runs_bad_test.go:5: a token header by hand",
		"tests/scenarios/runs/runs_bad_test.go:6: a switch of real programs by hand",
		"tests/scenarios/runs/runs_bad_test.go:8: the base by hand",
		"tests/scenarios/runs/runs_bad_test.go:9: SQL in a test needs a comment above it",
		"tests/scenarios/runs/runs_bad_test.go:1: TestRealBrowserHere drives the real browser",
		"tests/scenarios/runs/runs_bad_test.go:13: SQL in a test needs a comment above it",
		"tests/scenarios/runs/runs_ids_test.go:4: a block by its index id",
		"tests/harness/screen.go:3: a block of deck's own screen by its position",
		"tests/scenarios/runs/runs_ids_test.go:5: JSON of two keys compared as text",
		"tests/scenarios/runs/runs_ids_test.go:7: JSON of two keys compared as text",
		"tests/scenarios/runs/runs_ids_test.go:13: JSON of two keys compared as text",
	} {
		if !strings.Contains(all, want) {
			t.Errorf("missing violation %q in:\n%s", want, all)
		}
	}
	if len(vs) != 14 {
		t.Errorf("want exactly 14 violations, got %d:\n%s", len(vs), all)
	}
}

func TestDictionaryHasOnePhraseAMeaning(t *testing.T) {
	vs, err := lint.Words("../..")
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range vs {
		t.Error(v)
	}
}

func TestDictionaryCheckCatchesTwoPhrasesSaidAlike(t *testing.T) {
	vs, err := lint.Words("testdata/bad")
	if err != nil {
		t.Fatal(err)
	}
	// The exceptions of deck's dictionary are not in the fixture.
	vs = slices.DeleteFunc(vs, func(v lint.Violation) bool { return strings.Contains(v.Text, "sameWords lists") })
	if len(vs) != 1 || !strings.Contains(vs[0].String(), `"Create module" and "Create project"`) {
		t.Fatalf("one violation of two phrases, not of a phrase and its field: %v", vs)
	}
}

func TestRepositoryKeepsItsLayers(t *testing.T) {
	vs, err := lint.Layers("../..")
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range vs {
		t.Error(v)
	}
}

func TestLayersCatchAnImportUp(t *testing.T) {
	vs, err := lint.Layers("testdata/layers")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, v := range vs {
		got = append(got, v.String())
	}
	all := strings.Join(got, "\n")
	for _, want := range []string{
		"internal/store/store.go:6: internal/store (L1) imports internal/manifest (L2): an import goes only to a lower layer",
		"internal/stray/stray.go:1: package internal/stray is in no layer",
		"internal/app/a/a.go:4: internal/app/a imports the domain internal/app/b: only internal/app wires domains",
		"internal/api/api.go:3: internal/api imports the domain internal/app/tokens",
	} {
		if !strings.Contains(all, want) {
			t.Errorf("missing violation %q in:\n%s", want, all)
		}
	}
	if strings.Contains(all, "a.go:5") {
		t.Errorf("a domain imports a lower layer freely:\n%s", all)
	}
}

func TestRepositoryKeepsTablesToTheirList(t *testing.T) {
	vs, err := lint.Tables("../..")
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range vs {
		t.Error(v)
	}
}

func TestTablesCatchTestsOffTheList(t *testing.T) {
	vs, err := lint.TablesOf("testdata/tables", map[string][]string{
		"internal/egress": {"Public", "Local", "listed", "named"},
		"internal/store":  {"Q"},
	})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, v := range vs {
		got = append(got, v.String())
	}
	want := []string{
		"internal/egress/table_test.go:1: FuzzPublic tests no function of lint.Tabled for internal/egress",
		"internal/egress/table_test.go:1: TestNamed tests no function of lint.Tabled for internal/egress",
		"internal/egress/table_test.go:1: TestOther tests no function of lint.Tabled for internal/egress",
		"internal/egress/table_test.go:1: internal/egress.Local is in lint.Tabled without its table test TestLocal",
		"internal/egress/table_test.go:1: internal/egress.named is in lint.Tabled without its table test Test_named",
		"internal/home/within_test.go:1: a test outside tests/ is only the table test table_test.go of a function in lint.Tabled",
		"internal/store/table_test.go:1: a table test takes no harness: rows of input and answer only",
		"web/embed_test.go:1: a test outside tests/ is only the table test table_test.go of a function in lint.Tabled",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestRepositoryStatesLawsWithTables(t *testing.T) {
	vs, err := lint.Laws("../..")
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range vs {
		t.Error(v)
	}
}

func TestLawsCatchQuantifiersWithoutATable(t *testing.T) {
	vs, err := lint.LawsOf("testdata/laws", []string{"internal/egress/", "internal/api/who.go"}, map[string][]string{"internal/egress": {"Public"}})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, v := range vs {
		got = append(got, v.String())
	}
	tail := " is a law on the trust boundary: put "
	want := []string{
		`internal/api/who.go:3: "only"` + tail + `Who in lint.Tabled with its table test, or say it without the quantifier`,
		`internal/egress/egress.go:13: "every"` + tail + `this comment in lint.Tabled with its table test, or say it without the quantifier`,
		`internal/egress/egress.go:1: "only"` + tail + `this comment in lint.Tabled with its table test, or say it without the quantifier`,
		`internal/egress/egress.go:21: "every"` + tail + `this comment in lint.Tabled with its table test, or say it without the quantifier`,
		`internal/egress/egress.go:27: "never"` + tail + `this comment in lint.Tabled with its table test, or say it without the quantifier`,
		`internal/egress/egress.go:33: "never"` + tail + `this comment in lint.Tabled with its table test, or say it without the quantifier`,
		`internal/egress/egress.go:35: "every"` + tail + `this comment in lint.Tabled with its table test, or say it without the quantifier`,
		`internal/egress/egress.go:7: "never"` + tail + `Dial in lint.Tabled with its table test, or say it without the quantifier`,
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// TestDecksScreensShowNoMechanics: deck's shipped screens show no field of mechanics or process number unfolded.
// spec: SCR-034
func TestDecksScreensShowNoMechanics(t *testing.T) {
	vs, err := lint.Mechanics("../..")
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range vs {
		t.Error(v)
	}
}

func TestTheMechanicsCheckCatchesAScreenShowingThem(t *testing.T) {
	vs, err := lint.MechanicsOf("testdata/mechanics", []string{"bad.json/Lessons/meta", "bad.json/Gone/title"})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, v := range vs {
		got = append(got, v.String())
	}
	tail := "; put it under details, a collapsed block or a dialog (SCR-034)"
	want := []string{
		`internal/app/screens/shipped/bad.json:6: mechanics: text of block "Requests" shows payload` + tail,
		`internal/app/screens/shipped/bad.json:8: mechanics: Follows of block "Runs" shows a process number` + tail,
		`internal/lint/screens.go:1: mechanics: "bad.json/Gone/title" shows no mechanics now; take it out of mechanicsLeft`,
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}
