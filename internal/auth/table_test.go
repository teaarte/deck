package auth

import (
	"testing"
	"time"
)

func Test_claim(t *testing.T) {
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	asked := now.Add(-3 * time.Minute)
	base := func() *code {
		return &code{Secret: hash("mine"), Asked: asked, Until: asked.Add(CodeLife), Approved: now.Add(-time.Minute), Touched: now.Add(-2 * time.Minute)}
	}
	for _, row := range []struct {
		what   string
		edit   func(c *code) *code
		secret string
		want   claimed
	}{
		{"approved by a fresh touch, claimed by its own secret", func(c *code) *code { return c }, "mine", signsIn},
		{"spent: the file is gone", func(*code) *code { return nil }, "mine", refused},
		{"not approved yet", func(c *code) *code { c.Approved, c.Touched = time.Time{}, time.Time{}; return c }, "mine", waits},
		{"not approved yet, claimed by another secret", func(c *code) *code { c.Approved = time.Time{}; return c }, "theirs", refused},
		{"claimed by another browser's secret", func(c *code) *code { return c }, "theirs", refused},
		{"claimed with no secret", func(c *code) *code { return c }, "", refused},
		{"a code that pairs, with no secret of an asking browser", func(c *code) *code { c.Secret = ""; return c }, "", refused},
		{"past its end", func(c *code) *code { c.Until = now.Add(-time.Second); return c }, "mine", refused},
		{"at its end", func(c *code) *code { c.Until = now; return c }, "mine", signsIn},
		{"past its tries", func(c *code) *code { c.Tries = codeTries; return c }, "mine", refused},
		{"under its tries", func(c *code) *code { c.Tries = codeTries - 1; return c }, "mine", signsIn},
		{"the touch before the ask", func(c *code) *code { c.Touched = asked.Add(-time.Second); return c }, "mine", refused},
		{"the touch at the ask", func(c *code) *code { c.Touched = asked; return c }, "mine", signsIn},
		{"the touch over five minutes before the approval", func(c *code) *code {
			c.Asked, c.Touched = now.Add(-9*time.Minute), now.Add(-7*time.Minute)
			return c
		}, "mine", refused},
		{"the touch five minutes before the approval", func(c *code) *code {
			c.Asked, c.Touched = now.Add(-9*time.Minute), now.Add(-6*time.Minute)
			return c
		}, "mine", signsIn},
		{"approved with no touch", func(c *code) *code { c.Touched = time.Time{}; c.Asked = time.Time{}; return c }, "mine", refused},
		{"a touch after the approval, a clock that went back", func(c *code) *code { c.Touched = now; return c }, "mine", refused},
		{"an approval in the future", func(c *code) *code { c.Approved, c.Touched = now.Add(time.Minute), now; return c }, "mine", refused},
	} {
		if got := claim(row.edit(base()), row.secret, now); got != row.want {
			t.Errorf("claim: %s = %d, want %d", row.what, got, row.want)
		}
	}
}
