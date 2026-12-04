package wire

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
)

// The SSHSIG namespaces of the forge. A signature of a read is never the
// signature of an event, and the reverse. A change to either string makes
// each signature invalid: they name a protocol, not a label.
const (
	EventNamespace = "sshadowforge.event"
	ReadNamespace  = "sshadowforge.read"
	// ReadScheme is the scheme of the Authorization header of a signed read.
	ReadScheme = "SFD-SSHSIG"
)

// The fixed fields of PROTOCOL.sshsig.
const (
	sshsigMagic   = "SSHSIG"
	sshsigVersion = 1
	sshsigPEMType = "SSH SIGNATURE"
	sshsigHashAlg = "sha256"
)

func magic() [6]byte {
	var b [6]byte
	copy(b[:], sshsigMagic)
	return b
}

// signSSHSIG signs message in namespace ns and returns the armored SSHSIG.
// The signer can be a key in the process or an ssh-agent, with a plain key,
// a FIDO key or a certificate.
func signSSHSIG(signer ssh.Signer, ns string, message []byte) (string, error) {
	if !SignerKeyType(signer.PublicKey().Type()) {
		return "", fmt.Errorf("sfd: the signing key is %s; the forge needs Ed25519", signer.PublicKey().Type())
	}
	hash := sha256.Sum256(message)
	signed := ssh.Marshal(struct {
		Magic     [6]byte
		Namespace string
		Reserved  string
		HashAlg   string
		Hash      string
	}{magic(), ns, "", sshsigHashAlg, string(hash[:])})
	// Ed25519 ignores the random source, and so does an agent.
	sig, err := signer.Sign(nil, signed)
	if err != nil {
		return "", fmt.Errorf("sfd: sign: %w", err)
	}
	blob := ssh.Marshal(struct {
		Magic     [6]byte
		Version   uint32
		PublicKey string
		Namespace string
		Reserved  string
		HashAlg   string
		Signature string
	}{magic(), sshsigVersion, string(signer.PublicKey().Marshal()), ns, "", sshsigHashAlg, string(sigWire(sig))})
	return string(pem.EncodeToMemory(&pem.Block{Type: sshsigPEMType, Bytes: blob})), nil
}

// sigWire is the standard SSH encoding of a signature: the format and the
// blob. ssh.Signature has a third field, Rest, that ssh.Marshal would add;
// only a FIDO signature keeps it (the flags and the counter of the token).
func sigWire(sig *ssh.Signature) []byte {
	w := ssh.Marshal(struct {
		Format string
		Blob   string
	}{sig.Format, string(sig.Blob)})
	if sig.Format == ssh.KeyAlgoSKED25519 {
		w = append(w, sig.Rest...)
	}
	return w
}

// ReadMessage is the message that a signed read signs: the version, the
// method, the request URI and the Unix time, one per line.
func ReadMessage(method, uri string, t int64) []byte {
	return []byte("sfd-read-v1\n" + method + "\n" + uri + "\n" + strconv.FormatInt(t, 10))
}

// ReadAuthorization signs a read with signer and returns the value of the
// Authorization header. The gateway admits it for a certificate of ACP.
func ReadAuthorization(signer ssh.Signer, method, uri string, at time.Time) (string, error) {
	t := at.Unix()
	sig, err := signSSHSIG(signer, ReadNamespace, ReadMessage(method, uri, t))
	if err != nil {
		return "", err
	}
	key := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(signer.PublicKey())))
	raw, err := json.Marshal(map[string]any{"key": key, "time": t, "sig": sig})
	if err != nil {
		return "", fmt.Errorf("sfd: encode the read proof: %w", err)
	}
	return ReadScheme + " " + base64.StdEncoding.EncodeToString(raw), nil
}
