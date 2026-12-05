package sfdf

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/adrg/xdg"
	"golang.org/x/crypto/ssh"

	"github.com/infrashift/mrman/internal/forge"
	"github.com/infrashift/mrman/internal/forge/forgetypes"
	"github.com/infrashift/mrman/internal/forge/sfdf/wire"
	"github.com/infrashift/mrman/internal/vcs"
)

// Options configure a Driver.
type Options struct {
	// Host is the host of the forge, as [[forge.hosts]] names it.
	Host string
	// APIBase is the URL of the gateway, for example https://forge:8480.
	APIBase string
	// SSHAddress is host:port of sfd-gitd.
	SSHAddress string
	// HTTPClient carries the TLS settings of the host.
	HTTPClient *http.Client
	// Token is a bearer token of a machine; "" for a person.
	Token string
	// KeyFile signs for a machine; "" signs with the ssh-agent.
	KeyFile string
	// SigningKey names the key of the ssh-agent.
	SigningKey string
	// Runner runs git.
	Runner vcs.Runner
	// CacheDir holds the mirrors; "" is the cache directory of mrman.
	CacheDir string
	// Signer, when set, replaces the ssh-agent and the key file (tests).
	Signer ssh.Signer
	// Now is the clock; nil is time.Now.
	Now func() time.Time
	// WaitFor bounds the wait for the read model after a write; 0 is 10 s.
	WaitFor time.Duration
}

var _ forge.Forge = (*Driver)(nil)

// Driver is the forge driver of sshadowforge.
type Driver struct {
	opts Options
	gw   *gateway
	// remote, when set, replaces the URL of sfd-gitd of a repository (tests).
	remote func(name string) string
}

// New returns the driver of one host.
func New(o Options) (*Driver, error) {
	if o.APIBase == "" {
		return nil, forge.NewError(forgetypes.KindSshadowforge, "new", o.Host, forge.ErrorValidation,
			errors.New("set api_base of the host to the URL of the gateway (for example https://forge.example:8480)"))
	}
	if o.HTTPClient == nil {
		o.HTTPClient = http.DefaultClient
	}
	if o.Runner == nil {
		o.Runner = vcs.SystemRunner{}
	}
	if o.CacheDir == "" {
		o.CacheDir = filepath.Join(xdg.CacheHome, "mrman", "sfd")
	}
	if rest, ok := strings.CutPrefix(o.KeyFile, "~/"); ok {
		o.KeyFile = filepath.Join(xdg.Home, rest)
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.WaitFor == 0 {
		o.WaitFor = 10 * time.Second
	}
	d := &Driver{opts: o}
	d.gw = &gateway{base: strings.TrimRight(o.APIBase, "/"), host: o.Host, http: o.HTTPClient,
		signer: d.signer, token: o.Token, now: o.Now}
	return d, nil
}

// signer returns the key that signs. The agent is read again for each
// signature: `acpctl login` can renew the certificate while mrman runs.
func (d *Driver) signer() (ssh.Signer, error) {
	switch {
	case d.opts.Signer != nil:
		return d.opts.Signer, nil
	case d.opts.KeyFile != "":
		return wire.KeyFileSigner(d.opts.KeyFile)
	default:
		return wire.AgentSigner(d.opts.SigningKey)
	}
}

// ID is the kind of the forge.
func (d *Driver) ID() forgetypes.Kind { return forgetypes.KindSshadowforge }

// Capabilities of the forge. An event log has no draft, no atomic review
// and no edit; a review request is a job of the forge, not a filter.
func (d *Driver) Capabilities() forge.Capabilities {
	return forge.Capabilities{
		Approve:         true,
		ReviewSummaries: true,
		ReviewThreads:   true,
		// A thread of a person has a state (ADR-0069 of the forge), and a
		// thread of a finding has the state of its finding.
		ThreadResolution:  true,
		MultiLineComments: true,
		CommitRangeDiff:   true,
		// forge.Advisor and forge.Waiver (threads.go, write.go).
		StructuredFindings: true,
	}
}

// LocalCheckoutPath is "": the mirror is the source of the files.
func (d *Driver) LocalCheckoutPath() string { return "" }

// mirrorOf returns the mirror of a repository.
func (d *Driver) mirrorOf(repo forgetypes.Repository) (*mirror, error) {
	remote := "ssh://" + d.opts.SSHAddress + "/" + repo.Name + ".git"
	if d.remote != nil {
		remote = d.remote(repo.Name)
	} else if d.opts.SSHAddress == "" {
		return nil, forge.NewError(forgetypes.KindSshadowforge, "mirror", d.opts.Host, forge.ErrorValidation,
			errors.New("set ssh_address of the host to host:port of sfd-gitd"))
	}
	return &mirror{
		dir:        filepath.Join(d.opts.CacheDir, d.opts.Host, repo.Name+".git"),
		remote:     remote,
		runner:     d.opts.Runner,
		sshCommand: sshCommand(d.opts.KeyFile),
	}, nil
}

// gitErr puts a failure of git in the error taxonomy.
func (d *Driver) gitErr(op string, err error) error {
	return forge.NewError(forgetypes.KindSshadowforge, op, d.opts.Host, forge.ErrorNetwork, err).
		WithHint("the driver fetches over sfd-gitd with ssh; check ssh_address, the known_hosts entry and the ssh-agent")
}

// payloadOf reads the IDs of a pull request that GetPullRequest stored.
func payloadOf(pr *forge.PullRequestDetails) (payload, error) {
	var p payload
	err := json.Unmarshal(pr.ForgePayload, &p)
	if err == nil && p.ID == "" {
		err = errors.New("the payload has no ID")
	}
	if err != nil {
		return p, forge.NewError(forgetypes.KindSshadowforge, "payload", pr.Repository.Host, forge.ErrorValidation,
			fmt.Errorf("the pull request has no IDs of the forge; open it again: %w", err))
	}
	return p, nil
}

// prURL is the target of a pull request.
func prURL(repo forgetypes.Repository, n uint64) string {
	return fmt.Sprintf("%s://%s/%s#%d", Scheme, repo.Host, repo.Name, n)
}
