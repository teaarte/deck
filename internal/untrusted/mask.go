package untrusted

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/url"
	"slices"
	"strings"
)

// Forms are the forms of each secret of at least 4 bytes: as it is, escaped for JSON or a URL, and in base64 at the
// three offsets it may start at inside a longer text, less the characters it shares with its neighbours.
func Forms(secrets []string) [][]byte {
	var out []string
	for _, v := range secrets {
		for _, w := range []string{v, strings.TrimSpace(v)} {
			if len(w) < 4 {
				continue
			}
			quoted, _ := json.Marshal(w)
			out = append(out, w, string(quoted[1:len(quoted)-1]), url.QueryEscape(w), url.PathEscape(w))
			for _, enc := range []*base64.Encoding{base64.RawStdEncoding, base64.RawURLEncoding} {
				for k := range 3 {
					e := enc.EncodeToString(append(make([]byte, k), w...))
					out = append(out, e[(8*k+5)/6:8*(k+len(w))/6])
				}
			}
		}
	}
	slices.Sort(out)
	var forms [][]byte
	for _, f := range slices.Compact(out) {
		if len(f) >= 4 {
			forms = append(forms, []byte(f))
		}
	}
	return forms
}

// Mask replaces each form of a secret in a stream with [secret], a form split across pushes too; with refuse set it
// fails at the first form instead.
type Mask struct {
	forms  [][]byte
	refuse error
	pend   []byte
}

// NewMask is a mask of forms, nil for none.
func NewMask(forms [][]byte, refuse error) *Mask {
	if len(forms) == 0 {
		return nil
	}
	return &Mask{forms: forms, refuse: refuse}
}

// Push gives what of b and the text before it may go on masked; an end that may begin a form waits for more, or goes
// as it is when final. A nil mask gives b.
func (m *Mask) Push(b []byte, final bool) ([]byte, error) {
	if m == nil {
		return b, nil
	}
	m.pend = append(m.pend, b...)
	var out []byte
	for {
		at, n := -1, 0
		for _, f := range m.forms {
			if i := bytes.Index(m.pend, f); i >= 0 && (at < 0 || i < at || i == at && len(f) > n) {
				at, n = i, len(f)
			}
		}
		// A longer form may still begin at or before the one found and end past what came.
		wait := 0
		if !final {
			wait = m.held()
		}
		if at >= 0 && len(m.pend)-wait > at {
			if m.refuse != nil {
				m.pend = nil
				return nil, m.refuse
			}
			out = append(append(out, m.pend[:at]...), "[secret]"...)
			m.pend = m.pend[at+n:]
			continue
		}
		cut := len(m.pend) - wait
		if at >= 0 {
			cut = min(cut, at)
		}
		out = append(out, m.pend[:cut]...)
		m.pend = slices.Clone(m.pend[cut:])
		return out, nil
	}
}

// held is the length of the longest end of what waits that begins a form and is shorter than it.
func (m *Mask) held() int {
	longest := 0
	for _, f := range m.forms {
		longest = max(longest, len(f))
	}
	for k := min(len(m.pend), longest-1); k > 0; k-- {
		end := m.pend[len(m.pend)-k:]
		for _, f := range m.forms {
			if len(f) > k && bytes.HasPrefix(f, end) {
				return k
			}
		}
	}
	return 0
}

// Reader reads r through a mask of forms, r itself without forms.
func Reader(r io.Reader, forms [][]byte, refuse error) io.Reader {
	m := NewMask(forms, refuse)
	if m == nil {
		return r
	}
	return &masked{r: r, m: m}
}

type masked struct {
	r   io.Reader
	m   *Mask
	buf []byte
	out []byte
	err error
}

func (r *masked) Read(p []byte) (int, error) {
	for len(r.out) == 0 {
		if r.err != nil {
			return 0, r.err
		}
		if r.buf == nil {
			r.buf = make([]byte, 32<<10)
		}
		n, err := r.r.Read(r.buf)
		out, merr := r.m.Push(r.buf[:n], err != nil)
		if merr != nil {
			r.err = merr
			return 0, merr
		}
		r.out, r.err = out, err
	}
	n := copy(p, r.out)
	r.out = r.out[n:]
	return n, nil
}

// Redact replaces every form of a secret of at least 4 bytes in s with [secret] (Forms).
func Redact(s string, secrets []string) string {
	out, _ := NewMask(Forms(secrets), nil).Push([]byte(s), true)
	return string(out)
}
