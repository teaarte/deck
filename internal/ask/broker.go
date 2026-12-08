package ask

import (
	"context"
	"database/sql"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"deck2/internal/registry"
	"deck2/internal/store"
	"deck2/internal/store/db"
)

// The kinds of ask: a question of an agent, a request about a call, an unknown outcome, a sign-in and a module to
// enable. spec: GATE-036
const (
	KindQuestion = "question"
	// KindCall waits for the owner's answer to a call that needs a right: deck makes it once allowed, or the agent's
	// turn does for a tool of its provider.
	KindCall = "call"
	// KindUnknown is an external call whose outcome deck lost; the owner answers with one of UnknownAnswers.
	KindUnknown = "unknown"
	// KindSignIn asks the owner to sign in to a site or service, its payload naming the site or the tool, or to log a
	// provider in again and pick one of LoginAnswers.
	KindSignIn = "sign_in"
	// KindEnable is a draft that waits for the owner to enable it at the revision of its manifest its payload names;
	// deck.project_enable of that revision closes it, and no answer does.
	KindEnable = "enable"
)

// Enable is the payload of an ask of KindEnable: the revision of the manifest the owner enables.
type Enable struct {
	Revision int64 `json:"revision"`
}

// Enabled is the answer deck gives itself to the ask of a draft the owner enabled.
const Enabled = "enabled"

// CloseEnable closes the open asks of KindEnable of a project inside the caller's Tx with answer.
func CloseEnable(ctx context.Context, q *db.Queries, project int64, answer string, now time.Time) error {
	open, err := q.ListOpenProjectAsks(ctx, store.ID(project))
	if err != nil {
		return err
	}
	for _, a := range open {
		if a.Kind != KindEnable {
			continue
		}
		if _, err := q.AnswerAsk(ctx, db.AnswerAskParams{Answer: answer, Now: store.Time(now), ID: a.ID}); err != nil {
			return err
		}
	}
	return nil
}

// The states of an ask: open until answered, expired or dismissed.
const (
	StateOpen      = "open"
	StateAnswered  = "answered"
	StateExpired   = "expired"
	StateDismissed = "dismissed"
)

const (
	LoginRetry      = "retry"
	LoginNewSession = "new_session"
)

var LoginAnswers = []string{LoginRetry, LoginNewSession}

const (
	UnknownRetry = "retry"
	UnknownDone  = "done"
)

var UnknownAnswers = []string{UnknownRetry, UnknownDone}

// answers are what a kind may be answered with, "deny:" taking a reason after it, and what to say to another
// answer; a kind not listed takes any text.
var answers = map[string]struct {
	ok  []string
	say string
}{
	login:       {LoginAnswers, "answer a sign-in of a provider with retry or new_session"},
	KindUnknown: {UnknownAnswers, "answer an unknown outcome with retry or done"},
	KindEnable:  {nil, "a module is enabled by deck.project_enable of the revision of its manifest, with your passkey"},
	KindCall:    {[]string{"allow", "allow_work", "allow_always", "deny", "deny:"}, "answer a request with allow, allow_work, allow_always, deny or deny:<reason>"},
}

// login is the key of answers of a sign-in of a provider.
const login = "sign_in:provider"

// Check refuses an answer the ask does not take.
func Check(q db.Ask, answer string) error {
	kind := q.Kind
	if Provider(q) {
		kind = login
	}
	a, ok := answers[kind]
	if !ok || slices.ContainsFunc(a.ok, func(o string) bool { return answer == o || strings.HasSuffix(o, ":") && strings.HasPrefix(answer, o) }) {
		return nil
	}
	return registry.Invalid("%s", a.say)
}

// Provider says an ask is a sign-in of an agent's provider, which the owner answers with retry or new_session.
func Provider(q db.Ask) bool {
	if q.Kind != KindSignIn {
		return false
	}
	p, err := Decode[SignIn](q.Payload)
	return err == nil && p.Provider
}

// New stores an ask a process waits on in the caller's transaction; a zero expires is no deadline.
func New(ctx context.Context, q *db.Queries, processID int64, kind, text, payload string, expires time.Time) (db.Ask, error) {
	a, err := q.CreateAsk(ctx, db.CreateAskParams{ProcessID: processID, Kind: kind, Text: text, Payload: payload, ExpiresAt: At(expires)})
	return heard(ctx, q, a, err)
}

// ForProject stores an ask of a project that no process, or the given one, waits on.
func ForProject(ctx context.Context, q *db.Queries, workspace, project, processID int64, kind, text, payload string, expires time.Time) (db.Ask, error) {
	a, err := q.CreateProjectAsk(ctx, db.CreateProjectAskParams{ProcessID: sql.NullInt64{Int64: processID, Valid: processID != 0},
		WorkspaceID: workspace, ProjectID: store.ID(project), Kind: kind, Text: text, Payload: payload, ExpiresAt: At(expires)})
	return heard(ctx, q, a, err)
}

// heard keeps a new request of a process for its module to hear how it closes.
func heard(ctx context.Context, q *db.Queries, a db.Ask, err error) (db.Ask, error) {
	if err != nil || !a.ProcessID.Valid || a.Kind != KindCall {
		return a, err
	}
	return a, q.AddUnheardAsk(ctx, a.ID)
}

// Remark keeps a message of the owner for an open process; sql.ErrNoRows when the process has finished.
func Remark(ctx context.Context, q *db.Queries, processID int64, text, at string) (db.ProcessRemark, error) {
	return q.CreateRemark(ctx, db.CreateRemarkParams{ProcessID: processID, Text: text, CreatedAt: at})
}

// ErrNotOpen is what an answer to an ask that is answered or expired already gets.
var ErrNotOpen = registry.Gone("this ask is already answered or expired")

// Stale is the answer deck gives itself to a frozen call whose subject changed since it was asked for.
const Stale = "stale"

// Replaced is the answer deck gives itself to an ask a later one of the same process took the place of, with its id after.
const Replaced = "replaced:"

// ReplacedBy is the ask that took the place of one, or 0.
func ReplacedBy(answer string) int64 {
	n, _ := strconv.ParseInt(strings.TrimPrefix(answer, Replaced), 10, 64)
	if !strings.HasPrefix(answer, Replaced) {
		return 0
	}
	return n
}

// Link is the address of the ask on Today, where it comes first.
func Link(id int64) string { return "#/deck/cockpit?focus=" + strconv.FormatInt(id, 10) }

// Broker stores owner-facing asks and lets a live caller block until the owner answers. Waits end by the
// deck clock, checked at least every Poll, so a sleep of the machine does not stretch them.
type Broker struct {
	st   *store.Store
	Poll time.Duration

	mu      sync.Mutex
	waiters map[int64]chan string
	late    func(ctx context.Context, a db.Ask)
	// run runs work beside the calls unless deck stops.
	run func(func(context.Context)) bool
}

// NewBroker is the broker of a store; run runs work beside the calls unless deck stops.
func NewBroker(st *store.Store, run func(func(context.Context)) bool) *Broker {
	return &Broker{st: st, run: run, Poll: time.Second, waiters: map[int64]chan string{}}
}

// OnLateAnswer is called beside the call when an answer arrives and nobody is waiting live (the process has already
// stopped).
func (b *Broker) OnLateAnswer(f func(ctx context.Context, a db.Ask)) { b.late = f }

// Create stores an ask; a zero expires means it never expires by itself.
func (b *Broker) Create(ctx context.Context, processID int64, kind, text string, payload any, expires time.Time) (db.Ask, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return db.Ask{}, err
	}
	return b.CreateRaw(ctx, processID, kind, text, string(raw), expires)
}

// CreateRaw stores an ask with a payload that is already JSON, so it can be matched byte for byte later.
func (b *Broker) CreateRaw(ctx context.Context, processID int64, kind, text, payload string, expires time.Time) (db.Ask, error) {
	a, err := store.TxGet(b.st, ctx, func(ctx context.Context, q *db.Queries) (db.Ask, error) {
		return New(ctx, q, processID, kind, text, payload, expires)
	})
	if err != nil {
		return db.Ask{}, err
	}
	b.mu.Lock()
	b.waiters[a.ID] = make(chan string, 1)
	b.mu.Unlock()
	return a, nil
}

// Wait blocks until the ask is answered, the deck clock reaches until or ctx ends; ok is false without an answer.
func (b *Broker) Wait(ctx context.Context, id int64, until time.Time) (answer string, ok bool) {
	b.mu.Lock()
	ch := b.waiters[id]
	b.mu.Unlock()
	if ch == nil {
		return "", false
	}
	if a, err := b.st.Q.GetAsk(ctx, id); err == nil && a.State == StateAnswered {
		b.drop(id)
		return a.Answer, true
	} else if err == nil && a.State != StateOpen {
		b.drop(id)
		return "", false
	}
wait:
	for left := until.Sub(b.st.Now()); left > 0; left = until.Sub(b.st.Now()) {
		t := time.NewTimer(min(left, b.Poll))
		select {
		case a := <-ch:
			t.Stop()
			b.drop(id)
			return a, true
		case <-t.C:
		case <-ctx.Done():
			t.Stop()
			break wait
		}
	}
	b.drop(id)
	select {
	case a := <-ch:
		return a, true
	default:
		return "", false
	}
}

// Live reports whether a call waits on the ask right now.
func (b *Broker) Live(id int64) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.waiters[id] != nil
}

// Rejoin lets a call wait again on an open ask an earlier call gave up on; false when one waits on it already.
func (b *Broker) Rejoin(id int64) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.waiters[id] != nil {
		return false
	}
	b.waiters[id] = make(chan string, 1)
	return true
}

// At is a stored deadline; the zero time is none.
func At(t time.Time) sql.NullString {
	if t.IsZero() {
		return sql.NullString{}
	}
	return store.At(t)
}

func (b *Broker) drop(id int64) {
	b.mu.Lock()
	delete(b.waiters, id)
	b.mu.Unlock()
}

// Answer closes ask id with answer and hands it on.
func (b *Broker) Answer(ctx context.Context, id int64, answer string) error {
	if err := b.st.Tx(ctx, func(ctx context.Context, q *db.Queries) error { return b.AnswerIn(ctx, q, id, answer) }); err != nil {
		return err
	}
	return b.Woken(ctx, id, answer)
}

// AnswerIn closes ask id with answer inside the caller's Tx; Woken after its commit hands the answer on.
func (b *Broker) AnswerIn(ctx context.Context, q *db.Queries, id int64, answer string) error {
	n, err := q.AnswerAsk(ctx, db.AnswerAskParams{Answer: answer, Now: store.Time(b.st.Now()), ID: id})
	if err == nil && n == 0 {
		err = ErrNotOpen
	}
	return err
}

// Woken hands a committed answer to the call that waits on ask id, else to the late hook.
func (b *Broker) Woken(ctx context.Context, id int64, answer string) error {
	b.mu.Lock()
	ch := b.waiters[id]
	if ch != nil {
		ch <- answer
	}
	b.mu.Unlock()
	if ch != nil {
		return nil
	}
	if b.late != nil {
		a, err := b.st.Q.GetAsk(ctx, id)
		if err != nil {
			return err
		}
		b.run(func(context.Context) { b.late(context.WithoutCancel(ctx), a) })
	}
	return nil
}

// Denies says an answer is a no: deny, or deny with a reason after it.
func Denies(answer string) bool { return answer == "deny" || strings.HasPrefix(answer, "deny:") }
