package sfdf

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/infrashift/mrman/internal/forge"
	"github.com/infrashift/mrman/internal/forge/forgetypes"
	"github.com/infrashift/mrman/internal/forge/sfdf/wire"
)

// bodyLimit bounds a response body that the driver reads into memory.
const bodyLimit = 8 << 20

// gateway is the HTTP client of the query API and of /v1/commands.
//
// A read carries the bearer token when the host has one (a machine), else a
// signed read (Authorization: SFD-SSHSIG) when the signer is a certificate.
// A write always carries the signed event, and the token when there is one.
type gateway struct {
	base   string
	host   string
	http   *http.Client
	signer func() (ssh.Signer, error)
	token  string
	now    func() time.Time
}

// accepted is the answer of the gateway to an admitted event.
type accepted struct {
	EventID       string `json:"event_id"`
	CorrelationID string `json:"correlation_id"`
}

func (g *gateway) err(op string, kind forge.ErrorKind, status int, err error) error {
	fe := forge.NewError(forgetypes.KindSshadowforge, op, g.host, kind, err)
	fe.Status = status
	switch kind {
	case forge.ErrorAuth:
		return fe.WithHint("run `acpctl login` to put a person certificate in the ssh-agent")
	case forge.ErrorForbidden:
		return fe.WithHint("the forge needs the relation viewer on the repository to read it, and contributor to comment")
	default:
		return fe
	}
}

// authorizeRead sets the Authorization header of a read.
func (g *gateway) authorizeRead(req *http.Request) error {
	if g.token != "" {
		req.Header.Set("Authorization", "Bearer "+g.token)
		return nil
	}
	s, err := g.signer()
	if err != nil {
		return err
	}
	if _, ok := wire.CertificateOf(s.PublicKey()); !ok {
		return errors.New("a read needs a person certificate of ACP or a token; a plain key can only sign events")
	}
	auth, err := wire.ReadAuthorization(s, req.Method, req.URL.RequestURI(), g.now())
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", auth)
	return nil
}

// get reads path (with its query) into out.
func (g *gateway) get(ctx context.Context, op, path string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, g.base+path, http.NoBody)
	if err != nil {
		return g.err(op, forge.ErrorValidation, 0, err)
	}
	if err = g.authorizeRead(req); err != nil {
		return g.err(op, forge.ErrorAuth, 0, err)
	}
	body, err := g.do(op, req, http.StatusOK)
	if err != nil {
		return err
	}
	if err = json.Unmarshal(body, out); err != nil {
		return g.err(op, forge.ErrorServer, http.StatusOK, fmt.Errorf("decode %s: %w", path, err))
	}
	return nil
}

// submit signs ev, puts it in an envelope and posts it to /v1/commands.
func (g *gateway) submit(ctx context.Context, op string, ev *wire.Event, correlation string) (*accepted, error) {
	s, err := g.signer()
	if err != nil {
		return nil, g.err(op, forge.ErrorAuth, 0, err)
	}
	if err = ev.Sign(s); err != nil {
		return nil, g.err(op, forge.ErrorAuth, 0, err)
	}
	env, err := wire.NewEnvelope(ev, correlation)
	if err != nil {
		return nil, g.err(op, forge.ErrorValidation, 0, err)
	}
	raw, err := env.Marshal()
	if err != nil {
		return nil, g.err(op, forge.ErrorValidation, 0, err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.base+"/v1/commands", bytes.NewReader(raw))
	if err != nil {
		return nil, g.err(op, forge.ErrorValidation, 0, err)
	}
	req.Header.Set("Content-Type", wire.ContentType)
	if g.token != "" {
		req.Header.Set("Authorization", "Bearer "+g.token)
	}
	body, err := g.do(op, req, http.StatusAccepted)
	if err != nil {
		return nil, err
	}
	var acc accepted
	if err = json.Unmarshal(body, &acc); err != nil || acc.EventID == "" {
		return nil, g.err(op, forge.ErrorServer, http.StatusAccepted, fmt.Errorf("decode the answer of the gateway: %w (%s)", err, body))
	}
	return &acc, nil
}

// do sends req and returns the body when the status is want.
func (g *gateway) do(op string, req *http.Request, want int) ([]byte, error) {
	resp, err := g.http.Do(req)
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return nil, g.err(op, forge.ErrorCanceled, 0, err)
		}
		return nil, g.err(op, forge.ErrorNetwork, 0, err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, bodyLimit))
	if err != nil {
		return nil, g.err(op, forge.ErrorNetwork, resp.StatusCode, err)
	}
	if resp.StatusCode != want {
		detail := strings.TrimSpace(string(body))
		if len(detail) > 512 {
			detail = detail[:512]
		}
		return nil, g.err(op, forge.FromHTTPStatus(resp.StatusCode), resp.StatusCode,
			fmt.Errorf("%s %s: %s: %s", req.Method, req.URL.Path, resp.Status, detail))
	}
	return body, nil
}

// repoID resolves the name of a repository to the ID of the forge. The
// lookup never registers a name: only POST does that, and a reader must not.
func (g *gateway) repoID(ctx context.Context, name string) (string, error) {
	var out struct {
		ID string `json:"id"`
	}
	if err := g.get(ctx, "resolve_repository", "/v1/repositories?name="+url.QueryEscape(name), &out); err != nil {
		return "", err
	}
	if out.ID == "" {
		return "", g.err("resolve_repository", forge.ErrorNotFound, 0, fmt.Errorf("the forge has no repository %q", name))
	}
	return out.ID, nil
}
