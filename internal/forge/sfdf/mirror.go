package sfdf

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/infrashift/mrman/internal/forge"
	"github.com/infrashift/mrman/internal/vcs"
)

// mirror is a bare git repository of one repository of the forge, fetched
// over sfd-gitd (ADR-0003). The query API serves no diff and no files: they
// come from here.
type mirror struct {
	dir    string
	remote string
	runner vcs.Runner
	// sshCommand is core.sshCommand: plain ssh, which offers the keys of the
	// ssh-agent, or ssh with the key file of a machine.
	sshCommand string
}

// git runs git in the mirror.
func (m *mirror) git(args ...string) (string, error) {
	full := append([]string{"-c", "core.sshCommand=" + m.sshCommand}, args...)
	out, stderr, err := m.runner.Run(m.dir, "git", full...)
	if err != nil {
		return "", vcs.CommandError("git", args, out, stderr, err)
	}
	return string(out), nil
}

// sync makes the mirror the first time and fetches each branch.
func (m *mirror) sync() error {
	if _, err := os.Stat(filepath.Join(m.dir, "HEAD")); errors.Is(err, os.ErrNotExist) {
		if err = os.MkdirAll(m.dir, 0o700); err != nil {
			return fmt.Errorf("make the mirror %s: %w", m.dir, err)
		}
		if _, err = m.git("init", "--bare", "--quiet"); err != nil {
			return err
		}
	}
	_, err := m.git("fetch", "--prune", "--quiet", "--no-tags", m.remote, "+refs/heads/*:refs/heads/*")
	return err
}

// branch returns the commit of a branch, or "" when the branch is gone (a
// merged pull request can lose its branch).
func (m *mirror) branch(name string) string {
	out, err := m.git("rev-parse", "--verify", "--quiet", "refs/heads/"+name+"^{commit}")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

// mergeBase is the fork point of head from the tip of the base.
func (m *mirror) mergeBase(base, head string) (string, error) {
	out, err := m.git("merge-base", base, head)
	return strings.TrimSpace(out), err
}

// diff is the unified diff from one commit to another.
func (m *mirror) diff(from, to string) (string, error) {
	return m.git("diff", "--no-color", "--no-ext-diff", "-M", from, to)
}

// show reads a file at a commit.
func (m *mirror) show(sha, path string) (string, error) {
	return m.git("show", sha+":"+path)
}

// commits lists the commits from base (not included) to head, oldest first.
func (m *mirror) commits(base, head string) ([]forge.Commit, error) {
	out, err := m.git("log", "--reverse", "--format=%H%x1f%an%x1f%at%x1f%s", base+".."+head)
	if err != nil {
		return nil, err
	}
	var commits []forge.Commit
	for line := range strings.SplitSeq(strings.TrimRight(out, "\n"), "\n") {
		f := strings.Split(line, "\x1f")
		if len(f) != 4 {
			continue
		}
		c := forge.Commit{OID: f[0], ShortOID: short(f[0]), Author: f[1], Summary: f[3]}
		if sec, perr := strconv.ParseInt(f[2], 10, 64); perr == nil {
			t := time.Unix(sec, 0).UTC()
			c.Timestamp = &t
		}
		commits = append(commits, c)
	}
	return commits, nil
}

func short(sha string) string {
	if len(sha) > 7 {
		return sha[:7]
	}
	return sha
}

// sshCommand is the ssh of a mirror: with a key file, only that key (and its
// certificate, which ssh loads from <key>-cert.pub); else the ssh-agent.
func sshCommand(keyFile string) string {
	if keyFile == "" {
		return "ssh -o BatchMode=yes"
	}
	return "ssh -o BatchMode=yes -o IdentitiesOnly=yes -i " + shellQuote(keyFile)
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
