package untrusted

import (
	"encoding/base64"
	"errors"
	"testing"
)

func TestRedact(t *testing.T) {
	const s = "hunter22"
	for _, row := range []struct {
		text    string
		secrets []string
		want    string
		what    string
	}{
		{"pass hunter22 ok", []string{s}, "pass [secret] ok", "the secret as it is"},
		{"hunter22hunter22", []string{s}, "[secret][secret]", "each place it stands"},
		{"pin abc", []string{"abc"}, "pin abc", "a secret shorter than 4 bytes stays"},
		{"a:hunter22.", []string{" hunter22\n"}, "a:[secret].", "a secret with spaces around, trimmed"},
		{`{"p":"pa\"ss\\word"}`, []string{`pa"ss\word`}, `{"p":"[secret]"}`, "escaped for JSON"},
		{"q=a+b%26c%3Dd", []string{"a b&c=d"}, "q=[secret]", "escaped for a URL query"},
		{"/x/a%20b&c=d", []string{"a b&c=d"}, "/x/[secret]", "escaped for a URL path"},
		{base64.StdEncoding.EncodeToString([]byte(s)), []string{s}, "[secret]I=", "base64 from its first byte"},
		{base64.StdEncoding.EncodeToString([]byte("u:" + s)), []string{s}, "dTp[secret]g==", "base64 after two bytes"},
		{base64.StdEncoding.EncodeToString([]byte("x" + s + "!")), []string{s}, "eG[secret]IQ==", "base64 after one byte"},
		{base64.StdEncoding.EncodeToString([]byte(">>>>>>")), []string{">>>>>>"}, "[secret]", "base64 with + in it"},
		{base64.URLEncoding.EncodeToString([]byte(">>>>>>")), []string{">>>>>>"}, "[secret]", "URL-safe base64, - for +"},
		{"xabcdefx", []string{"abcd", "abcdef"}, "x[secret]x", "the longer of two secrets at one place"},
		{"nothing here", nil, "nothing here", "no secrets"},
	} {
		if got := Redact(row.text, row.secrets); got != row.want {
			t.Errorf("Redact(%q) = %q, want %q: %s", row.text, got, row.want, row.what)
		}
	}
}

func TestPush(t *testing.T) {
	refused := errors.New("refused")
	type step struct {
		in    string
		final bool
		out   string
		err   bool
	}
	for _, row := range []struct {
		forms  []string
		refuse error
		steps  []step
		what   string
	}{
		{[]string{"secret"}, nil, []step{{"my sec", false, "my ", false}, {"ret!", true, "[secret]!", false}}, "a form split across pushes"},
		{[]string{"abcdefgh"}, nil, []step{{"xabc", false, "x", false}, {"de", false, "", false}, {"fgh", true, "[secret]", false}},
			"a form longer than what waits, at a push that is not final"},
		{[]string{"abcdefgh"}, nil, []step{{"xabc", false, "x", false}, {"", true, "abc", false}}, "the start of a form goes as it is when final"},
		{[]string{"abcdefgh"}, nil, []step{{"xabcz", false, "xabcz", false}}, "a text that leaves the form goes on"},
		{[]string{"abcd", "abcdef"}, nil, []step{{"abcd", false, "", false}, {"ef", true, "[secret]", false}}, "a short form waits for a longer one"},
		{[]string{"abcd", "abcdef"}, nil, []step{{"abcd", false, "", false}, {"ex", true, "[secret]ex", false}}, "the short form when the longer does not come"},
		{[]string{"abcd"}, refused, []step{{"xxab", false, "xx", false}, {"cd", true, "", true}}, "refused at the first form"},
		{nil, nil, []step{{"abcd", false, "abcd", false}}, "no forms, no mask"},
	} {
		var forms [][]byte
		for _, f := range row.forms {
			forms = append(forms, []byte(f))
		}
		m := NewMask(forms, row.refuse)
		for i, st := range row.steps {
			out, err := m.Push([]byte(st.in), st.final)
			if string(out) != st.out || (err != nil) != st.err {
				t.Errorf("Push %d of %q = %q, %v; want %q, error %v: %s", i, st.in, out, err, st.out, st.err, row.what)
			}
		}
	}
}
