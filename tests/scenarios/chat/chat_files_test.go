package chat

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"deck2/internal/fault"
	deckhome "deck2/internal/home"
	"deck2/internal/provider"
	"deck2/internal/store/db"
	"deck2/tests/harness"
)

// TestOwnerAttachesFilesAndTopicsKnowTheirModule: an attached file belongs to the message, the turn that takes
// it gets a copy in its input folder; a topic knows the module it was opened on.
func TestOwnerAttachesFilesAndTopicsKnowTheirModule(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		return provider.Result{Text: "Read it."}
	}))

	e.Project("web", harness.Declared(harness.WebNotes))
	id := e.Upload("master", "plan.txt", "text/plain", "the plan")
	topic := e.Say(0, "look at the plan", map[string]any{"screen": `{"project":"web","screen":"main"}`, "files": []string{fmt.Sprint(id)}})
	e.MasterSaid(topic, 1)
	ms := e.ChatMessages(topic)
	var screen struct {
		Project string
		Files   []int64
	}
	_ = json.Unmarshal(ms[0].Screen, &screen)
	if !slices.Equal(screen.Files, []int64{id}) || strings.Contains(string(ms[0].Screen), "/") {
		t.Fatalf("the message keeps the id of the attached file, no path: %s", ms[0].Screen)
	}
	if raw, _ := json.Marshal(ms[0]); !strings.Contains(string(raw), fmt.Sprintf(`"files":[{"id":%d,"name":"plan.txt"}]`, id)) {
		t.Fatalf("the message lists its files by name: %s", raw)
	}
	prompt := e.Fake.Calls()[0].Prompt
	at := regexp.MustCompile(`(/\S+/input/` + fmt.Sprint(id) + `-plan\.txt)`).FindStringSubmatch(prompt)
	if at == nil {
		t.Fatalf("the master is told where the copy of the file is:\n%s", prompt)
	}
	if b, err := os.ReadFile(at[1]); err != nil || string(b) != "the plan" {
		t.Fatalf("the copy is in the input folder of the turn: %q %v", b, err)
	}
	if _, err := os.Stat(filepath.Join(deckhome.Layout(e.App.Cfg.Home).Work(), "projects")); err == nil {
		if m, _ := filepath.Glob(filepath.Join(deckhome.Layout(e.App.Cfg.Home).Work(), "projects", "*", "data", "attachments")); len(m) > 0 {
			t.Fatalf("nothing is copied into the data of master: %v", m)
		}
	}
	var ts []struct {
		ID      int64
		Project string
	}
	e.ChatTopics(false, &ts)
	if len(ts) != 1 || ts[0].Project != "web" {
		t.Fatalf("a topic knows the module of the screen it began on: %+v", ts)
	}
	e.Refused("deck.chat_send", map[string]any{"text": "x", "files": []string{"nope"}}, 422, "the id of an upload")
	e.Refused("deck.chat_send", map[string]any{"text": "again", "files": []string{fmt.Sprint(id)}}, 404, "no upload")
}

// TestARetriedMessageDoesNotAttachItsFilesAgain: a message sent again with its key is the one already
// sent, even when its upload is gone by now.
func TestARetriedMessageDoesNotAttachItsFilesAgain(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result { return provider.Result{Text: "Read it."} }))
	id := e.Upload("master", "plan.txt", "text/plain", "the plan")
	in := map[string]any{"text": "look at the plan", "files": []string{fmt.Sprint(id)}}
	var first, again struct{ Topic int64 }
	e.Pressing("k1").Must("deck.chat_send", in, &first)
	topic := first.Topic
	if err := os.Remove(filepath.Join(deckhome.Layout(e.App.Cfg.Home).Files(), fmt.Sprint(id))); err != nil {
		t.Fatal(err)
	}
	if e.Pressing("k1").Must("deck.chat_send", in, &again); again.Topic != topic {
		t.Fatalf("the retry is the message already sent: %d, not %d", again.Topic, topic)
	}
}

// TestTheFilesOfADeletedTopicGoWithTheTopic: a deleted topic keeps its attachments while it can be brought
// back, and they go when the topic itself goes a month later.
func TestTheFilesOfADeletedTopicGoWithTheTopic(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result { return provider.Result{Text: "Read it."} }), harness.WithClock())
	e.Tick()
	id := e.Upload("master", "plan.txt", "text/plain", "the plan")
	topic := e.Say(0, "look", map[string]any{"files": []string{fmt.Sprint(id)}})
	e.MasterSaid(topic, 1)
	e.Must("deck.chat_topic_delete", map[string]any{"topic": topic}, nil)
	path := filepath.Join(deckhome.Layout(e.App.Cfg.Home).Files(), fmt.Sprint(id))
	e.Clock.Add(25 * time.Hour)
	e.Tick()
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("the attachment of a deleted topic stays while the topic does: %v", err)
	}
	e.Clock.Add(30 * 24 * time.Hour)
	e.Tick()
	e.Clock.Add(25 * time.Hour)
	e.Tick()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("the attachment goes with the topic: %v", err)
	}
}

// TestADeletedTopicIsGoneAfterAMonth: the daily cleanup removes a topic deleted more than 30 days ago with its
// messages and summary; an archived topic stays.
func TestADeletedTopicIsGoneAfterAMonth(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result { return provider.Result{Text: "Noted."} }), harness.WithClock())
	e.Tick()
	gone := e.Say(0, "drop me")
	e.MasterSaid(gone, 1)
	kept := e.Say(0, "keep me")
	e.MasterSaid(kept, 1)
	e.Must("deck.document_save", map[string]any{"project": "master", "name": fmt.Sprintf("topics/%d/summary.md", gone), "kind": "artifact", "text": "s"}, nil)
	e.Must("deck.document_save", map[string]any{"project": "master", "name": fmt.Sprintf("topics/%dabc/keep.md", gone), "kind": "artifact", "text": "k"}, nil)
	e.Must("deck.chat_topic_delete", map[string]any{"topic": gone}, nil)
	e.Must("deck.chat_topic_archive", map[string]any{"topic": kept, "archived": true}, nil)
	e.Clock.Add(31 * 24 * time.Hour)
	e.Tick()
	var n int
	// The rows of a deleted topic, which no read shows.
	if err := e.SQLRow(`SELECT (SELECT COUNT(*) FROM chat_message WHERE topic_id = ?) + (SELECT COUNT(*) FROM chat_topic WHERE id = ?)
		+ (SELECT COUNT(*) FROM document WHERE name = ?)`, gone, gone, fmt.Sprintf("topics/%d/summary.md", gone)).Scan(&n); err != nil || n != 0 {
		t.Fatalf("the deleted topic, its messages and summary are gone: %d %v", n, err)
	}
	var ts []struct{ ID int64 }
	e.ChatTopics(true, &ts)
	if len(ts) != 1 || ts[0].ID != kept {
		t.Fatalf("the archive stays: %+v", ts)
	}
	if code, out := e.Call("deck.document_get", map[string]any{"project": "master", "name": fmt.Sprintf("topics/%dabc/keep.md", gone)}); code != 200 {
		t.Fatalf("a document of another name stays: %d %s", code, out)
	}
}

// TestTheOwnerDeletesAMessageTheMasterHasNotTaken: while the master's reply waits for a slot, the owner's next
// message waits too; the owner deletes it with its file, and a message a turn took stays.
func TestTheOwnerDeletesAMessageTheMasterHasNotTaken(t *testing.T) {
	t.Parallel()
	release := make(chan struct{})
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		if c.Command() == "work" {
			select {
			case <-release:
			case <-ctx.Done():
			}
			return provider.Result{Structured: json.RawMessage(`{}`)}
		}
		return provider.Result{Text: "Hi."}
	}))

	e.Must("deck.setting_set", map[string]any{"name": "agent_limit", "value": "1"}, nil)
	busy := e.Run(e.Project("busy", harness.Declared(harness.TestManifest([]string{harness.AgentCommand("work", "")}, nil))), "work")
	e.WaitState(busy, "running")
	topic := e.Say(0, "first")
	mp, _ := e.App.Store.Q.GetProjectByName(context.Background(), db.GetProjectByNameParams{WorkspaceID: 1, Name: "master"})
	file := e.Upload("master", "plan.txt", "text/plain", "the plan")
	e.Say(topic, "second, sent by mistake", map[string]any{"files": []string{fmt.Sprint(file)}})
	var ms []harness.ChatMessage
	ms = e.ChatMessages(topic)
	if len(ms) != 2 || ms[0].Process == 0 || ms[1].Process != 0 {
		t.Fatalf("the first message is taken by the reply that waits for a slot, the second waits: %+v", ms)
	}
	e.Refused("deck.chat_message_delete", map[string]any{"message": ms[0].ID}, 409, "taken")
	if ms[0].Delete != nil || ms[1].Delete == nil {
		t.Fatalf("only the message no reply took has its delete: %+v", ms)
	}
	if code, out := e.Press(ms[1].Delete); code != 200 {
		t.Fatalf("the delete of the server takes the message back: %d %s", code, out)
	}
	if left := e.ChatMessages(topic); len(left) != 1 || left[0].ID != ms[0].ID {
		t.Fatalf("only the message nobody took goes: %+v; the busy run: %+v", left, e.Proc(busy))
	}
	if fs, _ := e.App.Store.Q.ListFilesOf(context.Background(), db.ListFilesOfParams{ProjectID: mp.ID, OwnerKind: "chat_message", OwnerID: ms[1].ID}); len(fs) != 0 {
		t.Fatalf("its file goes with it: %+v", fs)
	}
	close(release)
	e.MasterSaid(topic, 1)
	if p := e.Fake.Calls()[len(e.Fake.Calls())-1].Prompt; strings.Contains(p, "by mistake") {
		t.Fatalf("the master never hears a deleted message:\n%s", p)
	}
}

// TestAReplyThatCannotGiveItsFilesFailsOnce: a message whose file is not the master's any more fails one reply
// with the error on the message, and the topic does not start reply after reply.
func TestAReplyThatCannotGiveItsFilesFailsOnce(t *testing.T) {
	t.Parallel()
	fake := &harness.Fake{Script: func(ctx context.Context, c *harness.Call) provider.Result { return provider.Result{Text: "Read it."} }}
	e := harness.New(t, harness.WithProvider(fake))
	e.Project("web", harness.Declared(harness.WebNotes))
	id := e.Upload("web", "plan.txt", "text/plain", "the plan")
	topic := e.Say(0, "hello")
	e.MasterSaid(topic, 1)
	e.Until("the first reply to end", func() bool { return e.Proc(1).State == "done" })
	// A message an older deck kept with a file of another project, which deck.chat_send refuses.
	e.SQL(`INSERT INTO chat_message (topic_id, role, text, context) VALUES (?, 'owner', 'old plan', ?)`,
		topic, fmt.Sprintf(`{"files":[%d]}`, id))
	e.Say(topic, "and now")
	e.Until("the message shows the failed reply", func() bool {
		for _, m := range e.ChatMessages(topic) {
			if m.Text == "old plan" && m.Reply != nil && m.Reply.State == "error" && strings.Contains(m.Reply.Error, "no file") {
				return true
			}
		}
		return false
	})
	// No reply after reply comes; the end of the first reply may start the failed one before "and now" comes.
	time.Sleep(300 * time.Millisecond)
	runs, failed := e.RunsOf("master", "reply"), 0
	for _, r := range runs {
		if r.State == "error" {
			failed++
		}
	}
	if failed != 1 || len(runs) > 3 {
		t.Fatalf("one reply for the first message and one failed reply: %+v", runs)
	}
}

// pictureModule is a module whose model command draws a picture, and a collection of pictures a media block shows.
var pictureModule = harness.Manifest(`{"collections": [{"name": "pics", "description": "Pictures", "key": "title", "display": "title",
    "schema": {"type": "object", "properties": {"title": {"type": "string"}, "file": {}}, "required": ["title"]}}],
  "commands": [
    {"name": "picture", "title": "Picture", "description": "Draws a scene.",
     "input": {"type": "object", "properties": {"scene": {"type": "string"}}},
     "executor": {"type": "model", "kind": "image", "prompt": "Draw the scene."}}],
  "screens": [{"name": "main", "title": "Pictures", "blocks": [
    {"type": "media", "title": "Pictures", "source": {"collection": "pics", "sort": "title"}, "item": {"file": "file", "title": "title"}}]}],
  "menu": ["main"]}`)

// TestAFileOfAResultIsNamedByTheIdMediaTakes: a result names the file it made by the id it was kept under, and a
// media block takes that id as a number or as digits; the name the file had is no file.
func TestAFileOfAResultIsNamedByTheIdMediaTakes(t *testing.T) {
	t.Parallel()
	api := harness.NewModels(t, map[string]func(int, map[string]any) (int, string, string){
		"/api/v1/chat/completions": func(int, map[string]any) (int, string, string) {
			return 200, "application/json", harness.PictureAnswer(0.04)
		},
	})
	e := harness.New(t)
	e.Must("deck.connection_set", map[string]any{"name": "openrouter", "api": "openai", "url": api.URL + "/api/v1", "key": "sk-or"}, nil)
	e.Must("deck.model_set", map[string]any{"connection": "openrouter", "model": "google/gemini-3.1-flash-lite-image", "kind": "image"}, nil)
	e.Must("deck.assignment_set", map[string]any{"role": "image", "models": []string{"openrouter/google/gemini-3.1-flash-lite-image"}}, nil)
	e.Project("art", harness.Declared(pictureModule))
	got := e.WaitState(e.Start("art", "picture", map[string]any{"scene": "a desk"}), "done", "error")
	var res struct {
		File  any `json:"file"`
		Files []struct {
			Path string `json:"path"`
			File int64  `json:"file"`
		} `json:"files"`
	}
	if got.State != "done" || json.Unmarshal(got.Result, &res) != nil || len(res.Files) != 1 || res.Files[0].File == 0 || res.File != fmt.Sprint(res.Files[0].File) {
		t.Fatalf("the result names its file by the id it was kept under: %s", got.Result)
	}
	id := res.Files[0].File
	var fs []struct {
		ID   int64
		Name string
	}
	e.Must("deck.files_list", map[string]any{"process": got.ID}, &fs)
	var name string
	for _, f := range fs {
		if f.ID == id {
			name = f.Name
		}
	}
	e.Must("deck.record_upsert", map[string]any{"project": "art", "collection": "pics", "records": harness.Jsonl(
		map[string]any{"title": "a number", "file": id}, map[string]any{"title": "b digits", "file": fmt.Sprint(id)},
		map[string]any{"title": "c name", "file": name})}, nil)
	var lines []struct{ Title, URL, Error string }
	pics := e.Read("art", "main", nil).Block("Pictures")
	_ = json.Unmarshal(pics.Data["files"], &lines)
	at := fmt.Sprintf("/api/files/%d", id)
	if len(lines) != 3 || lines[0].URL != at || lines[1].URL != at || lines[2].URL != "" || !strings.Contains(lines[2].Error, "a stored file is named by its id") {
		t.Fatalf("media shows the file by its id and its digits, not by its name: %s", pics.Data["files"])
	}
}

// TestFilesOfAReplyShowInTheChat: what a reply of the master leaves in its results folder shows under its message; a
// link of its text is no file of it.
func TestFilesOfAReplyShowInTheChat(t *testing.T) {
	t.Parallel()
	var linked int64
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result {
		results := c.Req.Dirs[len(c.Req.Dirs)-1]
		if err := os.WriteFile(filepath.Join(results, "voice-1.wav"), []byte("RIFF"), 0o600); err != nil {
			return provider.Fail(fault.TaskFailed, err.Error())
		}
		return provider.Result{Text: fmt.Sprintf("Here it is, and [the old one](#/file/%d).", linked)}
	}))

	e.Project("art", harness.Declared(pictureModule))
	linked = e.Upload("art", "old.txt", "text/plain", "an older take")
	topic := e.Say(0, "make a voice")
	e.MasterSaid(topic, 1)
	var view struct {
		Messages []struct {
			Role  string
			Files []struct {
				ID   int64
				Name string
				URL  string
			}
		}
	}
	// The files of a run come to its reply once the run is done, a moment after its words.
	e.Until("the reply with its file", func() bool {
		e.ChatRead(map[string]any{"topic": fmt.Sprint(topic)}, &view)
		return len(view.Messages[len(view.Messages)-1].Files) > 0
	})
	m := view.Messages[len(view.Messages)-1]
	if m.Role != "master" || len(m.Files) != 1 || m.Files[0].Name != "voice-1.wav" {
		t.Fatalf("the reply shows the file it made, not the one it links to: %+v", m)
	}
}

// TestAPictureOfAnEarlierMessageStaysWhereItWasNamed: the turn of the next message, which resumes the session, reads
// the picture of the first one at the path the first one named, in a folder it does not write.
func TestAPictureOfAnEarlierMessageStaysWhereItWasNamed(t *testing.T) {
	t.Parallel()
	e := harness.New(t, harness.WithAgent(func(ctx context.Context, c *harness.Call) provider.Result { return provider.Result{Text: "Seen."} }))
	id := e.Upload("master", "image.png", "image/png", "a picture")
	topic := e.Say(0, "look at this", map[string]any{"files": []string{fmt.Sprint(id)}})
	e.MasterSaid(topic, 1)
	e.Say(topic, "and what is on it?")
	e.MasterSaid(topic, 2)
	calls := e.Fake.Calls()
	named := regexp.MustCompile(`read-only: (\S+?\.png)`).FindStringSubmatch(calls[0].Prompt)
	if len(calls) != 2 || named == nil || calls[1].SessionID != calls[0].SessionID {
		t.Fatalf("the second message resumes the session of the first, which was given the picture: %d %v", len(calls), named)
	}
	if !slices.Contains(calls[1].Given, filepath.Dir(named[1])) || slices.Contains(calls[1].Dirs, filepath.Dir(named[1])) {
		t.Fatalf("the second turn reads the input folder of the first and does not write it: given %v, writes %v", calls[1].Given, calls[1].Dirs)
	}
	if b, err := os.ReadFile(named[1]); err != nil || string(b) != "a picture" {
		t.Fatalf("the picture is still where it was named: %q %v", b, err)
	}
}
