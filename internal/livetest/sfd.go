package livetest

import (
	"os"
	"strconv"
)

// The environment of the live test of the sshadowforge driver (mrman
// ADR-0001..0004). The end-to-end test of the forge (../sshadowforge,
// scripts/e2e.sh with SFD_E2E_MRMAN) sets it for a stack it starts.
const (
	// EnvSFD is the URL of the gateway; it opts the run into the test.
	EnvSFD = "MRMAN_LIVE_SFD"
	// EnvSFDSSH is host:port of sfd-gitd.
	EnvSFDSSH = "MRMAN_LIVE_SFD_SSH"
	// EnvSFDRepo and EnvSFDPR name the open pull request; EnvSFDFile is a
	// file of two or more lines that it adds.
	EnvSFDRepo = "MRMAN_LIVE_SFD_REPO"
	EnvSFDPR   = "MRMAN_LIVE_SFD_PR"
	EnvSFDFile = "MRMAN_LIVE_SFD_FILE"
	// EnvSFDAgentKey and EnvSFDAgentToken are the key file and the bearer
	// token of a machine with the relations agent and viewer.
	EnvSFDAgentKey   = "MRMAN_LIVE_SFD_AGENT_KEY"
	EnvSFDAgentToken = "MRMAN_LIVE_SFD_AGENT_TOKEN" //nolint:gosec // G101: the name of a variable, not a credential
	// EnvSFDPersonKey is the key file of a maintainer who is not the author,
	// or "agent" for a person certificate in the ssh-agent. Only a
	// certificate signs reads, so with a key file the machine reads.
	EnvSFDPersonKey = "MRMAN_LIVE_SFD_PERSON_KEY"
)

// SFDEnv is the environment of the live test of the sshadowforge driver.
type SFDEnv struct {
	Gateway, SSH, Repo, File string
	PR                       uint64
	AgentKey, AgentToken     string
	PersonKey                string
}

// PersonInAgent reports whether the person signs with the ssh-agent.
func (e SFDEnv) PersonInAgent() bool { return e.PersonKey == "agent" }

// SFD reads the environment. It returns false, and the name of the first
// variable that is not set, when the test does not run.
func SFD() (SFDEnv, string) {
	e := SFDEnv{
		Gateway: os.Getenv(EnvSFD), SSH: os.Getenv(EnvSFDSSH), Repo: os.Getenv(EnvSFDRepo),
		File: os.Getenv(EnvSFDFile), AgentKey: os.Getenv(EnvSFDAgentKey),
		AgentToken: os.Getenv(EnvSFDAgentToken), PersonKey: os.Getenv(EnvSFDPersonKey),
	}
	for name, v := range map[string]string{EnvSFD: e.Gateway, EnvSFDSSH: e.SSH, EnvSFDRepo: e.Repo, EnvSFDFile: e.File,
		EnvSFDAgentKey: e.AgentKey, EnvSFDAgentToken: e.AgentToken, EnvSFDPersonKey: e.PersonKey} {
		if v == "" {
			return e, name
		}
	}
	n, err := strconv.ParseUint(os.Getenv(EnvSFDPR), 10, 64)
	if err != nil || n == 0 {
		return e, EnvSFDPR
	}
	e.PR = n
	return e, ""
}
