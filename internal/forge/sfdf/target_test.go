package sfdf

import (
	"net/url"
	"testing"

	"github.com/infrashift/mrman/internal/forge/forgetypes"
)

func TestParseTargetURL(t *testing.T) {
	good := map[string]forgetypes.Repository{
		"sfd://Forge.Example/hello#7":          {Kind: forgetypes.KindSshadowforge, Host: "forge.example", Name: "hello"},
		"sfd://forge.example:8480/hello.git#7": {Kind: forgetypes.KindSshadowforge, Host: "forge.example", Name: "hello"},
	}
	for in, want := range good {
		u, _ := url.Parse(in)
		got, ok := ParseTargetURL(u)
		if !ok || *got.Repository != want || got.Number != 7 {
			t.Errorf("%s: %+v %v", in, got, ok)
		}
	}
	for _, in := range []string{"https://forge.example/hello#7", "sfd://forge.example/hello", "sfd://forge.example/a/b#7",
		"sfd:///hello#7", "sfd://forge.example/hello#0", "sfd://forge.example/hello#x"} {
		u, _ := url.Parse(in)
		if got, ok := ParseTargetURL(u); ok {
			t.Errorf("%s: claimed %+v", in, got)
		}
	}
	if _, ok := ParseTargetURL(nil); ok {
		t.Error("nil URL")
	}
}

func TestParseRepoPath(t *testing.T) {
	if r, ok := ParseRepoPath("forge.example", []string{"hello.git"}); !ok || r.Name != "hello" || r.Owner != "" ||
		r.Kind != forgetypes.KindSshadowforge {
		t.Errorf("%+v %v", r, ok)
	}
	for _, segs := range [][]string{nil, {"a", "b"}, {".git"}} {
		if _, ok := ParseRepoPath("forge.example", segs); ok {
			t.Errorf("%q claimed", segs)
		}
	}
	if _, ok := ParseRepoPath("", []string{"a"}); ok {
		t.Error("no host")
	}
}
