// Package sfdf is the forge driver of sshadowforge, an event-sourced forge
// on SSH (ADR-0001 to ADR-0004). It reads through the query API of the
// gateway, signs each write as a NOSTR event with the ssh-agent, and reads
// the diff from a git mirror that it fetches over sfd-gitd.
package sfdf

import (
	"net/url"
	"strconv"
	"strings"

	"github.com/infrashift/mrman/internal/forge"
	"github.com/infrashift/mrman/internal/forge/forgetypes"
)

// Scheme is the scheme of a target: sfd://<host>/<repository>#<number>.
const Scheme = "sfd"

// ParseTargetURL claims sfd://<host>/<repository>#<number>. A repository of
// the forge has a name and no owner.
func ParseTargetURL(u *url.URL) (*forge.Target, bool) {
	if u == nil || u.Scheme != Scheme {
		return nil, false
	}
	host := strings.ToLower(u.Hostname())
	segs := segments(u.Path)
	if host == "" || len(segs) != 1 {
		return nil, false
	}
	n, err := strconv.ParseUint(u.Fragment, 10, 64)
	if err != nil || n == 0 {
		return nil, false
	}
	repo := forgetypes.Repository{Kind: forgetypes.KindSshadowforge, Host: host, Name: strings.TrimSuffix(segs[0], ".git")}
	return &forge.Target{Repository: &repo, Number: n}, true
}

// ParseRepoPath reads the path of a remote of sfd-gitd: one segment, the
// name of the repository, with an optional .git.
func ParseRepoPath(host string, segs []string) (*forgetypes.Repository, bool) {
	if len(segs) != 1 {
		return nil, false
	}
	name := strings.TrimSuffix(segs[0], ".git")
	if name == "" || host == "" {
		return nil, false
	}
	return &forgetypes.Repository{Kind: forgetypes.KindSshadowforge, Host: host, Name: name}, true
}

func segments(path string) []string {
	var out []string
	for s := range strings.SplitSeq(path, "/") {
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}
