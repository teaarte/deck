package protocol

import "deck2/internal/manifest"

// The states of a block's data.
const (
	StateReady = "ready"
	StateEmpty = "empty"
	StateError = "error"
)

// List names the field of a block's data its items go in.
type List string

// The lists of a block's data.
const (
	ListRows  List = "rows"
	ListItems List = "items"
	ListFiles List = "files"
	ListLines List = "lines"
)

// Ready is the data of a block that drew.
func Ready() Data { return Data{"state": StateReady} }

// Value is the data of a block that drew one value.
func Value(v any) Data { return Ready().Value(v) }

// Empty is the data of a block with nothing to show, with the text it shows then.
func Empty(text string) Data { return Ready().Empty(text, "") }

// Error is the data of a block that failed, with why.
func Error(text string) Data { return Data{"state": StateError, "error": text} }

// Log is the data of a log block: its lines, and when the process started, the button that writes to its agent and
// the project of the files a message carries, each when its read gives it.
func Log(lines, since, say, attach any) Data {
	d := Ready()
	d["lines"] = lines
	for k, v := range map[string]any{"since": since, "say": say, "attach": attach} {
		if v != nil {
			d[k] = v
		}
	}
	return d
}

// State is the state of the data: ready, empty or error.
func (d Data) State() string {
	s, _ := d["state"].(string)
	return s
}

// Empty makes the data empty with the text it shows then, and its list, when it has one, an empty one.
func (d Data) Empty(text string, list List) Data {
	d["state"] = StateEmpty
	if text != "" {
		d["empty"] = text
	}
	if list != "" {
		d[string(list)] = []any{}
	}
	return d
}

// Value sets the value of the data.
func (d Data) Value(v any) Data { d["value"] = v; return d }

// Rows sets the rows of a table.
func (d Data) Rows(rows []Row) Data { d[string(ListRows)] = rows; return d }

// Items sets the items of a list.
func (d Data) Items(items []Item) Data { d[string(ListItems)] = items; return d }

// Files sets the files of a media block.
func (d Data) Files(files []File) Data { d[string(ListFiles)] = files; return d }

// More sets how many items the limit of the source left out.
func (d Data) More(n int) Data { d["more"] = n; return d }

// Filters sets the choices the owner narrows the block by.
func (d Data) Filters(f []Filter) Data { d["filters"] = f; return d }

// Head sets the buttons in the head of the block.
func (d Data) Head(acts []*manifest.Press) Data { d["head"] = acts; return d }

// Actions sets the buttons of the block.
func (d Data) Actions(acts []*manifest.Press) Data { d["actions"] = acts; return d }

// Crumbs sets the steps of the folder a file manager shows.
func (d Data) Crumbs(c []Crumb) Data { d["crumbs"] = c; return d }

// Board sets the lanes of a board.
func (d Data) Board(b Board) Data { d["board"] = b; return d }

// Tone sets the tone of the data; none leaves it unset.
func (d Data) Tone(t string) Data {
	if t != "" {
		d["tone"] = t
	}
	return d
}

// Compared sets the value of a stat for the previous period and, when changed, its change from it as a fraction.
func (d Data) Compared(previous any, change float64, changed bool) Data {
	d["previous"] = previous
	if changed {
		d["change"] = change
	}
	return d
}

// Quiet marks an empty block the client leaves out of sight.
func (d Data) Quiet() Data { d["quiet"] = true; return d }

// Filter is a choice the owner narrows a block by.
type Filter struct {
	Field   string   `json:"field"`
	Search  bool     `json:"search,omitzero"`
	Label   string   `json:"label,omitzero"`
	Value   string   `json:"value,omitzero"`
	Param   bool     `json:"param,omitzero"`
	Options []string `json:"options"`
	Labels  []string `json:"labels,omitzero"`
	// Format is how the blocks after the filter show its field, tag when as tags.
	Format string `json:"format,omitzero"`
}

// Row is a row of a table: its id, its cells and its buttons, and by cell its tone, details, icon and mark.
type Row struct {
	ID      any               `json:"id"`
	Cells   []any             `json:"cells"`
	Tones   []any             `json:"tones,omitzero"`
	Details []any             `json:"details,omitzero"`
	Icons   []any             `json:"icons,omitzero"`
	Logos   []any             `json:"logos,omitzero"`
	Actions []*manifest.Press `json:"actions"`
}

// Column is a column of a table as its node says it.
type Column struct {
	Label    string `json:"label"`
	Format   string `json:"format,omitzero"`
	Currency string `json:"currency,omitzero"`
	Pick     string `json:"pick,omitzero"`
}

// Item is a line of a list.
type Item struct {
	ID        any      `json:"id"`
	Title     string   `json:"title"`
	Lane      string   `json:"lane,omitzero"`
	Text      string   `json:"text,omitzero"`
	Meta      string   `json:"meta,omitzero"`
	Icon      string   `json:"icon,omitzero"`
	Since     string   `json:"since,omitzero"`
	Details   string   `json:"details,omitzero"`
	Tone      string   `json:"tone,omitzero"`
	Kind      string   `json:"kind,omitzero"`
	Group     string   `json:"group,omitzero"`
	Logo      string   `json:"logo,omitzero"`
	Logos     []string `json:"logos,omitzero"`
	Cover     *Picture `json:"cover,omitzero"`
	Questions any      `json:"questions,omitzero"`
	Marks     any      `json:"marks,omitzero"`
	// Links are the ids of the items a node of a diagram leads to; Cron its schedules, which the client says in words.
	Links   []any    `json:"links,omitzero"`
	Cron    []string `json:"cron,omitzero"`
	Actions []any    `json:"actions"`
}

// File is a line of a media block: the file it names, or why there is none.
type File struct {
	ID      any               `json:"id"`
	Title   string            `json:"title,omitzero"`
	Name    string            `json:"name,omitzero"`
	Type    string            `json:"type,omitzero"`
	Size    *int64            `json:"size,omitzero"`
	URL     string            `json:"url,omitzero"`
	Thumb   string            `json:"thumb,omitzero"`
	Width   int               `json:"width,omitzero"`
	Height  int               `json:"height,omitzero"`
	Color   string            `json:"color,omitzero"`
	Icon    string            `json:"icon,omitzero"`
	Meta    string            `json:"meta,omitzero"`
	Cover   *Picture          `json:"cover,omitzero"`
	Error   string            `json:"error,omitzero"`
	Actions []*manifest.Press `json:"actions,omitzero"`
}

// Crumb is a step of the folder a file manager shows, with the button that opens it.
type Crumb struct {
	Label  string          `json:"label"`
	Action *manifest.Press `json:"action,omitzero"`
}

// Board is the lanes of a board: the field of its items and the values of its enum with their labels.
type Board struct {
	Field string `json:"field"`
	Lanes []Lane `json:"lanes"`
}

// Lane is a value of a board with its label.
type Lane struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// Chart is the value of a chart: the x of each point, its series, and the details of each point.
type Chart struct {
	X       []any  `json:"x"`
	Series  []Plot `json:"series"`
	Details []any  `json:"details,omitzero"`
}

// Plot is a series of a chart; a nil value is a gap.
type Plot struct {
	Label  string     `json:"label"`
	Values []*float64 `json:"values"`
}

// Card is the value of a card: its fields and buttons.
type Card struct {
	Fields  []Field           `json:"fields"`
	Actions []*manifest.Press `json:"actions"`
}

// Field is a field of a card and how the client shows its value.
type Field struct {
	Label    string `json:"label"`
	Value    any    `json:"value"`
	Format   string `json:"format,omitzero"`
	Currency string `json:"currency,omitzero"`
	Markdown bool   `json:"markdown,omitzero"`
	Tone     string `json:"tone,omitzero"`
}

// Form is the value of a form: the commands it calls with their schemas, and its values, fixed and offered.
type Form struct {
	Project  string              `json:"project"`
	Commands []map[string]any    `json:"commands"`
	Values   map[string]any      `json:"values,omitzero"`
	Record   int64               `json:"record,omitzero"`
	Send     *manifest.Press     `json:"send,omitzero"`
	Readonly []string            `json:"readonly,omitzero"`
	Fixed    map[string]any      `json:"fixed,omitzero"`
	Choices  map[string][]Option `json:"choices,omitzero"`
	KeepOpen bool                `json:"keep_open,omitzero"`
}

// Option is a value a form offers for a field, in the owner's words.
type Option struct {
	Group string `json:"group,omitzero"`
	Icon  string `json:"icon,omitzero"`
	Label string `json:"label"`
	Logo  string `json:"logo,omitzero"`
	Note  string `json:"note,omitzero"`
	Value any    `json:"value"`
}

// Custom is the value of a custom block: its HTML and what its frame is given.
type Custom struct {
	HTML    string            `json:"html,omitzero"`
	Actions []*manifest.Press `json:"actions"`
	Project string            `json:"project"`
	Name    string            `json:"name,omitzero"`
	Items   []map[string]any  `json:"items,omitzero"`
	Record  map[string]any    `json:"record,omitzero"`
	Params  map[string]any    `json:"params,omitzero"`
	Size    *int              `json:"size,omitzero"`
	Whole   *Whole            `json:"whole,omitzero"`
}

// Doc is the value of a document block: the document with its revisions and the button that saves it.
type Doc struct {
	ID        any             `json:"id"`
	Project   string          `json:"project"`
	Name      any             `json:"name"`
	Kind      any             `json:"kind"`
	Text      *string         `json:"text,omitzero"`
	Revision  any             `json:"revision"`
	Editable  bool            `json:"editable"`
	Revisions []Revision      `json:"revisions"`
	Record    any             `json:"record,omitzero"`
	Save      *manifest.Press `json:"save,omitzero"`
	Size      *int            `json:"size,omitzero"`
	Whole     *Whole          `json:"whole,omitzero"`
}

// Revision is a revision of a document, with the button that reverts to it.
type Revision struct {
	Revision  any             `json:"revision"`
	Author    any             `json:"author"`
	Reason    any             `json:"reason"`
	CreatedAt any             `json:"created_at"`
	Revert    *manifest.Press `json:"revert,omitzero"`
}
