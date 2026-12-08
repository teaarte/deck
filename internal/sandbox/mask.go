package sandbox

import (
	"encoding/base64"
	"io"
	"os"
	"slices"

	"deck2/internal/untrusted"
)

// secretsOf are the secrets of b and of its door: the key, also as a proxy's Basic credentials.
func secretsOf(b Box, door *Door) []string {
	secrets := slices.Clone(b.Secrets)
	if door != nil {
		secrets = append(secrets, door.key, base64.StdEncoding.EncodeToString([]byte("deck:"+door.key)))
	}
	return secrets
}

// masking is a mask of one stream by the forms of the secrets (untrusted.Forms), nil without secrets.
func masking(secrets []string) *untrusted.Mask {
	return untrusted.NewMask(untrusted.Forms(secrets), nil)
}

// maskedWriter writes to w what the program writes, masked.
type maskedWriter struct {
	w io.Writer
	m *untrusted.Mask
}

func (mw *maskedWriter) Write(b []byte) (int, error) {
	if out, _ := mw.m.Push(b, false); len(out) > 0 {
		if _, err := mw.w.Write(out); err != nil {
			return 0, err
		}
	}
	return len(b), nil
}

func (mw *maskedWriter) flush() {
	if out, _ := mw.m.Push(nil, true); len(out) > 0 {
		_, _ = mw.w.Write(out)
	}
	if f, ok := mw.w.(flusher); ok {
		f.flush()
	}
}

// flusher passes on what it holds once its program is done.
type flusher interface{ flush() }

// writerOf is w masked by m, w itself without a mask.
func writerOf(w io.Writer, m *untrusted.Mask) io.Writer {
	if m == nil {
		return w
	}
	return &maskedWriter{w: w, m: m}
}

// readerOf is f masked by the forms of secrets, f itself without them.
func readerOf(f *os.File, secrets []string) io.ReadCloser {
	forms := untrusted.Forms(secrets)
	if len(forms) == 0 {
		return f
	}
	return struct {
		io.Reader
		io.Closer
	}{untrusted.Reader(f, forms, nil), f}
}
