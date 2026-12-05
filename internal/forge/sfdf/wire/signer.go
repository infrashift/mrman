package wire

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
)

// agentDialTimeout bounds the connection to the ssh-agent socket.
const agentDialTimeout = 10 * time.Second

// ErrNoSigner tells that no key can sign for the forge. A person runs
// `acpctl login`, which puts a person certificate in the ssh-agent.
var ErrNoSigner = errors.New("sfd: no key can sign for the forge; run `acpctl login` to put a person certificate in the ssh-agent, or set key_file")

// AgentSigner returns a signer of the ssh-agent at $SSH_AUTH_SOCK. want is
// a public key in the authorized_keys form, or "". The connection stays open
// for the life of the signer.
func AgentSigner(want string) (ssh.Signer, error) {
	sock := os.Getenv("SSH_AUTH_SOCK")
	if sock == "" {
		return nil, fmt.Errorf("%w (SSH_AUTH_SOCK is not set)", ErrNoSigner)
	}
	d := net.Dialer{Timeout: agentDialTimeout}
	conn, err := d.DialContext(context.Background(), "unix", sock)
	if err != nil {
		return nil, fmt.Errorf("sfd: connect to the ssh-agent: %w", err)
	}
	signers, err := agent.NewClient(conn).Signers()
	if err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("sfd: list the keys of the ssh-agent: %w", err)
	}
	s, err := PickSigner(signers, want)
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	return s, nil
}

// PickSigner chooses the signer for the forge from the keys of an agent.
//
//   - With want, the certificate of the named key wins over the plain key:
//     the person CA vouches for it.
//   - With no want, the one Ed25519 key, or the one certificate when the
//     agent holds a key and its certificate.
func PickSigner(signers []ssh.Signer, want string) (ssh.Signer, error) {
	var ed, certs []ssh.Signer
	for _, s := range signers {
		if !SignerKeyType(s.PublicKey().Type()) {
			continue
		}
		ed = append(ed, s)
		if _, ok := CertificateOf(s.PublicKey()); ok {
			certs = append(certs, s)
		}
	}
	if want != "" {
		return pickNamed(ed, want)
	}
	switch {
	case len(ed) == 1:
		return ed[0], nil
	case len(certs) == 1:
		return certs[0], nil
	case len(ed) == 0:
		return nil, ErrNoSigner
	}
	return nil, fmt.Errorf("sfd: the ssh-agent holds %d Ed25519 keys and certificates; name one with signing_key", len(ed))
}

func pickNamed(ed []ssh.Signer, want string) (ssh.Signer, error) {
	target, err := NormalizePubKey(want)
	if err != nil {
		return nil, err
	}
	var plain ssh.Signer
	for _, s := range ed {
		pub := s.PublicKey()
		if cert, ok := CertificateOf(pub); ok {
			if authorized(cert.Key) == target {
				return s, nil
			}
			continue
		}
		if authorized(pub) == target {
			plain = s
		}
	}
	if plain == nil {
		return nil, fmt.Errorf("%w (the ssh-agent does not hold %s)", ErrNoSigner, target)
	}
	return plain, nil
}

// KeyFileSigner reads a private key file with no passphrase, for a machine
// such as the review agent. When <path>-cert.pub exists, the signer is the
// certificate.
func KeyFileSigner(path string) (ssh.Signer, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("sfd: read the key file: %w", err)
	}
	s, err := ssh.ParsePrivateKey(raw)
	if err != nil {
		return nil, fmt.Errorf("sfd: parse the key file %s: %w", path, err)
	}
	certRaw, err := os.ReadFile(path + "-cert.pub")
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("sfd: read the certificate: %w", err)
	}
	pub, err := parseAuthorized(certRaw)
	if err != nil {
		return nil, fmt.Errorf("sfd: parse the certificate: %w", err)
	}
	cert, ok := pub.(*ssh.Certificate)
	if !ok {
		return nil, fmt.Errorf("sfd: %s-cert.pub is not a certificate", path)
	}
	return ssh.NewCertSigner(cert, s)
}

// CertificateOf returns the certificate of pub. A signer of the ssh-agent
// gives its key as an *agent.Key, not as an *ssh.Certificate, so a
// certificate there must be parsed from its wire form.
func CertificateOf(pub ssh.PublicKey) (*ssh.Certificate, bool) {
	if cert, ok := pub.(*ssh.Certificate); ok {
		return cert, true
	}
	if !strings.HasSuffix(pub.Type(), "-cert-v01@openssh.com") {
		return nil, false
	}
	parsed, err := ssh.ParsePublicKey(pub.Marshal())
	if err != nil {
		return nil, false
	}
	cert, ok := parsed.(*ssh.Certificate)
	return cert, ok
}

func authorized(pub ssh.PublicKey) string {
	b := ssh.MarshalAuthorizedKey(pub)
	return string(b[:len(b)-1])
}
