package settings

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"image"
	"io"
	"strings"
	"unicode/utf8"

	"deck2/internal/access"
	"deck2/internal/events"
	"deck2/internal/files"
	"deck2/internal/registry"
	"deck2/internal/settings"
	"deck2/internal/store"
	"deck2/internal/store/db"
)

// States are the fixed states of the mascot, a frame each. spec: SCR-038
var States = []string{"idle", "thinking", "working", "waiting", "done", "error"}

// frameBytes bounds a frame of the mascot; nameRunes its name.
const (
	frameBytes = 2 << 20
	nameRunes  = 40
)

// Pictures keep the frames of the mascot.
type Pictures interface {
	// Keep stores a file for a project as an upload.
	Keep(ctx context.Context, act registry.Actor, project, name, ctype string, body io.Reader) (int64, error)
	// Drop deletes the uploads a frame did not take.
	Drop(ctx context.Context, ids ...int64)
}

// frameSlot is the slot of the master's picture of a state of the mascot.
func frameSlot(state string) string { return "mascot:" + state }

// mascotFrames are where the client reads the frame of each state.
type mascotFrames struct {
	Idle     string `json:"idle"`
	Thinking string `json:"thinking"`
	Working  string `json:"working"`
	Waiting  string `json:"waiting"`
	Done     string `json:"done"`
	Error    string `json:"error"`
}

// at is the frame of a state, as a pointer to fill or read.
func (f *mascotFrames) at(state string) *string {
	return map[string]*string{"idle": &f.Idle, "thinking": &f.Thinking, "working": &f.Working, "waiting": &f.Waiting,
		"done": &f.Done, "error": &f.Error}[state]
}

// mascotView is the mascot: its name and its frames, none while it is today's Deki.
type mascotView struct {
	Name   string        `json:"name"`
	Frames *mascotFrames `json:"frames,omitempty"`
}

type mascotGetIn struct{}

func (s *Service) mascotGet(ctx context.Context, act registry.Actor, _ mascotGetIn) (mascotView, error) {
	out := mascotView{Name: settings.MascotName(ctx, s.St.Q, act.Workspace, registry.Lang(ctx))}
	m, err := access.Master(ctx, s.St.Q, act.Workspace)
	if err != nil {
		return out, nil
	}
	var fr mascotFrames
	for _, st := range States {
		pic, err := s.St.Q.GetPicture(ctx, db.GetPictureParams{ProjectID: m.ID, Slot: frameSlot(st), Scheme: "light"})
		if errors.Is(err, sql.ErrNoRows) {
			return out, nil
		}
		if err != nil {
			return out, err
		}
		*fr.at(st) = files.At(pic.FileID)
	}
	out.Frames = &fr
	return out, nil
}

type mascotSetIn struct {
	Name     string `opt:"" desc:"The name the mascot and the master are shown by; as it was without one"`
	Idle     string `type:"file" opt:"" desc:"The frame of idle: an upload, a stored file of the master, or results/<name> of the calling process"`
	Thinking string `type:"file" opt:"" desc:"The frame of thinking, as idle"`
	Working  string `type:"file" opt:"" desc:"The frame of working, as idle"`
	Waiting  string `type:"file" opt:"" desc:"The frame of waiting for the owner, as idle"`
	Done     string `type:"file" opt:"" desc:"The frame of done, as idle"`
	Error    string `type:"file" opt:"" desc:"The frame of error, as idle"`
	Reset    bool   `opt:"" desc:"Back to today's Deki: drops the name and the frames, given alone"`
}

// frame is a checked frame of a state, its picture's format and side.
type frame struct {
	state, format string
	side          int
	name          string
	data          []byte
}

// mascotSet names the mascot, gives it six frames, or both, or resets it; a frame is refused unless all six are one picture type of
// one square size within frameBytes. spec: SCR-038
func (s *Service) mascotSet(ctx context.Context, act registry.Actor, in mascotSetIn) (any, error) {
	name := strings.TrimSpace(in.Name)
	if name != "" && (utf8.RuneCountInString(name) > nameRunes || strings.ContainsAny(name, "\r\n\t")) {
		return nil, registry.Invalid("the name of the mascot is one line of at most %d letters", nameRunes)
	}
	refs := map[string]string{"idle": in.Idle, "thinking": in.Thinking, "working": in.Working, "waiting": in.Waiting,
		"done": in.Done, "error": in.Error}
	var given, missing []string
	for _, st := range States {
		if strings.TrimSpace(refs[st]) == "" {
			missing = append(missing, st)
		} else {
			given = append(given, st)
		}
	}
	if in.Reset {
		if name != "" || len(given) > 0 {
			return nil, registry.Invalid("reset goes alone, without a name or frames")
		}
		return s.mascotReset(ctx, act)
	}
	if name == "" && len(given) == 0 {
		return nil, registry.Invalid("give the mascot a name, its six frames, or both")
	}
	if len(given) > 0 && len(missing) > 0 {
		return nil, registry.Invalid("give a frame for each of the six states (%s); missing: %s",
			strings.Join(States, ", "), strings.Join(missing, ", "))
	}
	m, err := access.Master(ctx, s.St.Q, act.Workspace)
	if err != nil {
		return nil, err
	}
	var frames []frame
	for _, st := range given {
		f, err := s.checkFrame(ctx, act, m, st, refs[st])
		if err != nil {
			return nil, err
		}
		if len(frames) > 0 && (f.format != frames[0].format || f.side != frames[0].side) {
			return nil, registry.Invalid("the frame of %s is %s of %d×%d, the frame of %s %s of %d×%d: all six are one picture type of one size",
				st, f.format, f.side, f.side, frames[0].state, frames[0].format, frames[0].side, frames[0].side)
		}
		frames = append(frames, f)
	}
	kept, err := s.keepFrames(ctx, act, m, frames)
	if err != nil {
		return nil, err
	}
	err = s.St.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
		if name != "" {
			if err := settings.SetMascotName(ctx, q, act.Workspace, name); err != nil {
				return err
			}
		}
		for i, f := range frames {
			if err := s.putFrame(ctx, q, m.ID, f.state, kept[i]); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		s.Pictures.Drop(ctx, kept...)
		return nil, err
	}
	return s.mascotGet(ctx, act, mascotGetIn{})
}

// mascotReset makes the mascot today's Deki again; its frames go to the trash.
func (s *Service) mascotReset(ctx context.Context, act registry.Actor) (any, error) {
	m, err := access.Master(ctx, s.St.Q, act.Workspace)
	if err != nil {
		return nil, err
	}
	err = s.St.Tx(ctx, func(ctx context.Context, q *db.Queries) error {
		if err := settings.SetMascotName(ctx, q, act.Workspace, ""); err != nil {
			return err
		}
		for _, st := range States {
			if err := s.dropFrame(ctx, q, m.ID, st); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.mascotGet(ctx, act, mascotGetIn{})
}

// checkFrame reads the frame of a state once from a file of the master or the calling process, refused unless a
// square picture within frameBytes; the bytes it checked are the bytes kept.
func (s *Service) checkFrame(ctx context.Context, act registry.Actor, m db.Project, state, file string) (frame, error) {
	ref, err := files.Resolve(ctx, s.Home, s.St.Q, m.ID, act.ProcessID, file)
	if err != nil {
		return frame{}, err
	}
	r, _, err := ref.Open()
	if err != nil {
		return frame{}, err
	}
	data, err := io.ReadAll(io.LimitReader(r, frameBytes+1))
	r.Close()
	if err != nil {
		return frame{}, err
	}
	if len(data) > frameBytes {
		return frame{}, registry.Invalid("the frame of %s is more than %d bytes", state, frameBytes)
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return frame{}, registry.Invalid("the frame of %s, %s, is not a picture", state, ref.Name)
	}
	if cfg.Width != cfg.Height || cfg.Width == 0 {
		return frame{}, registry.Invalid("the frame of %s is %d×%d, not a square", state, cfg.Width, cfg.Height)
	}
	return frame{state: state, format: format, side: cfg.Width, name: ref.Name, data: data}, nil
}

// keepFrames stores the frames as uploads of the master, before the transaction that takes them.
func (s *Service) keepFrames(ctx context.Context, act registry.Actor, m db.Project, frames []frame) ([]int64, error) {
	var kept []int64
	for _, f := range frames {
		id, err := s.Pictures.Keep(ctx, registry.OwnerIn(act.Workspace), m.Name, f.name, "image/"+f.format, bytes.NewReader(f.data))
		if err != nil {
			s.Pictures.Drop(ctx, kept...)
			return nil, err
		}
		kept = append(kept, id)
	}
	return kept, nil
}

// dropFrame sends the master's picture of a state of the mascot to the trash, if it has one.
func (s *Service) dropFrame(ctx context.Context, q *db.Queries, master int64, state string) error {
	slot := frameSlot(state)
	old, err := q.GetPicture(ctx, db.GetPictureParams{ProjectID: master, Slot: slot, Scheme: "light"})
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if _, err := q.BindFile(ctx, db.BindFileParams{OwnerKind: files.TrashKind, OwnerID: s.St.Now().Unix(), ID: old.FileID,
		ProjectID: master, FromKind: files.PictureKind, FromID: old.ID}); err != nil {
		return err
	}
	return q.DeletePicture(ctx, db.DeletePictureParams{ProjectID: master, Slot: slot, Scheme: "light"})
}

// putFrame makes a stored file the master's picture of a state of the mascot; the one before goes to the trash.
func (s *Service) putFrame(ctx context.Context, q *db.Queries, master int64, state string, file int64) error {
	if err := s.dropFrame(ctx, q, master, state); err != nil {
		return err
	}
	pic, err := q.PutPicture(ctx, db.PutPictureParams{ProjectID: master, Slot: frameSlot(state), Scheme: "light", FileID: file,
		Now: store.Time(s.St.Now())})
	if err != nil {
		return err
	}
	_, err = q.BindFile(ctx, db.BindFileParams{OwnerKind: files.PictureKind, OwnerID: pic.ID, ID: file, ProjectID: master,
		FromKind: "upload", FromID: 0})
	return err
}

// mascotCommands are the commands of the mascot.
func (s *Service) mascotCommands() []*registry.Command {
	return []*registry.Command{
		registry.Read("mascot_get", "Mascot",
			"The mascot: the name it and the master are shown by, and the frame of each of its six states (idle, thinking, working, waiting, done, error); no frames while it is today's Deki.",
			registry.OwnerSide, s.mascotGet).Brings(registry.FromDeck).On(events.Settings, events.Files),
		registry.Def("mascot_set", "Set mascot",
			"Names the mascot, gives it six frames, one a state, or both; reset makes it today's Deki again. The six frames share one picture type and square size, each at most 2 MB. The master's project keeps its name and rights.",
			registry.OwnerSide, s.mascotSet).Brings(registry.FromDeck).Stays(),
	}
}
