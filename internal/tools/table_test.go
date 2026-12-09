package tools

import (
	"testing"

	"deck2/internal/egress"
)

func Test_on(t *testing.T) {
	anySite := egress.Policy{Any: true}
	one := egress.Policy{Granted: []egress.Place{{Host: "93.184.215.14"}}}
	for _, row := range []struct {
		sites egress.Policy
		page  string
		on    bool
		what  string
	}{
		{anySite, "https://93.184.215.14/a", true, "an https page of a public address"},
		{anySite, "http://93.184.215.14:8080/", true, "an http page on its own port"},
		{one, "https://93.184.215.14/", true, "a page of a granted address"},
		{one, "https://93.184.215.15/", false, "a page of an address not granted"},
		{anySite, "ftp://93.184.215.14/f", false, "a page of another scheme"},
		{anySite, "file:///etc/passwd", false, "a file"},
		{anySite, "javascript:alert(1)", false, "a script"},
		{anySite, "about:blank", false, "a page with no host"},
		{anySite, "http://127.0.0.1/", false, "deck's own machine"},
		{anySite, "http://192.168.1.2/", false, "the local network without a grant"},
		{anySite, "%zz", false, "no URL"},
	} {
		if got := on(row.sites, row.page); got != row.on {
			t.Errorf("on(%q) = %v, want %v: %s", row.page, got, row.on, row.what)
		}
	}
}
