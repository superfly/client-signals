package clientsignals

import (
	"encoding/binary"
	"errors"
	"strconv"
	"strings"
)

// SSH sessions carry the same five signals as HTTP requests, as environment
// variables named LC_{PREFIX}_CLIENT_{FIELD}: Fly-Client-Agent-Source becomes
// LC_FLY_CLIENT_AGENT_SOURCE. The LC_ prefix is what stock OpenSSH clients
// send (SendEnv LANG LC_*) and stock servers accept (AcceptEnv LANG LC_*).
// See spec/ssh-env.md.

// sshEnvFields are the field names, in the fixed order SSHSetEnvOption emits
// them.
var sshEnvFields = []string{"INTERACTIVE", "PARENT", "AGENT", "AGENT_SOURCE", "CI"}

// sshEnvName returns the SSH environment variable name for one field under
// prefix: "LC_" + the uppercased prefix with '-' replaced by '_' +
// "_CLIENT_" + the field.
func sshEnvName(prefix, field string) string {
	return "LC_" + strings.ToUpper(strings.ReplaceAll(prefix, "-", "_")) + "_CLIENT_" + field
}

// sshEnvPairs returns the variables for s in the fixed field order. Fields
// are present exactly when the matching header would be.
func sshEnvPairs(prefix string, s Signals) [][2]string {
	values := map[string]string{
		"INTERACTIVE": strconv.FormatBool(s.Interactive),
		"PARENT":      s.Parent,
	}
	if s.Agent != "" {
		values["AGENT"] = s.Agent
		values["AGENT_SOURCE"] = s.AgentSource
	}
	if s.CI {
		values["CI"] = "true"
	}

	pairs := make([][2]string, 0, len(values))
	for _, field := range sshEnvFields {
		if value, ok := values[field]; ok {
			pairs = append(pairs, [2]string{sshEnvName(prefix, field), value})
		}
	}

	return pairs
}

// SSHEnv returns the LC_FLY_CLIENT_* environment variables describing s, for
// SSH clients to send with each session's env requests. Uses
// DefaultHeaderPrefix ("Fly").
func (s Signals) SSHEnv() map[string]string {
	return s.SSHEnvWithPrefix(DefaultHeaderPrefix)
}

// SSHEnvWithPrefix is like SSHEnv but uses the same prefix a caller passes to
// WrapTransportWithPrefix: "Acme-Corp" gives LC_ACME_CORP_CLIENT_*.
func (s Signals) SSHEnvWithPrefix(prefix string) map[string]string {
	pairs := sshEnvPairs(prefix, s)
	env := make(map[string]string, len(pairs))
	for _, pair := range pairs {
		env[pair[0]] = pair[1]
	}

	return env
}

// SSHSetEnvOption returns an OpenSSH option, for `ssh -o <value>`, that sends
// the variables from SSHEnv. SetEnv (OpenSSH 7.8+) sends them whatever the
// client's SendEnv configuration says. Clients older than 7.8 reject the
// option and fail the whole command, so callers must check the client's
// version (ssh -V) before passing it. Every value is a finite token or a
// sanitized agent name, so none needs quoting.
func (s Signals) SSHSetEnvOption() string {
	return s.SSHSetEnvOptionWithPrefix(DefaultHeaderPrefix)
}

// SSHSetEnvOptionWithPrefix is like SSHSetEnvOption but with a custom prefix.
func (s Signals) SSHSetEnvOptionWithPrefix(prefix string) string {
	pairs := sshEnvPairs(prefix, s)
	assignments := make([]string, 0, len(pairs))
	for _, pair := range pairs {
		assignments = append(assignments, pair[0]+"="+pair[1])
	}

	return "SetEnv=" + strings.Join(assignments, " ")
}

// SSHEnvSetter is satisfied by *golang.org/x/crypto/ssh.Session, without this
// package importing it.
type SSHEnvSetter interface {
	Setenv(name, value string) error
}

// sshRequestSender is satisfied by *golang.org/x/crypto/ssh.Session.
type sshRequestSender interface {
	SendRequest(name string, wantReply bool, payload []byte) (bool, error)
}

// ApplySSHEnv sends the variables from SSHEnv on session. It must be called
// before the session's Shell, Run, Start, or RequestSubsystem.
//
// When session also has SendRequest (as *ssh.Session does), each variable is
// sent as an env request with want_reply=false, so applying them costs no
// round trips; a server's rejections are then not reported. Otherwise each
// Setenv is called in turn, which for a library that waits for each reply
// costs one round trip per variable. A server that rejects a variable does not
// stop the others from being sent; the rejections are returned joined, and
// callers will usually ignore them.
func (s Signals) ApplySSHEnv(session SSHEnvSetter) error {
	return s.ApplySSHEnvWithPrefix(session, DefaultHeaderPrefix)
}

// ApplySSHEnvWithPrefix is like ApplySSHEnv but with a custom prefix.
func (s Signals) ApplySSHEnvWithPrefix(session SSHEnvSetter, prefix string) error {
	pairs := sshEnvPairs(prefix, s)

	if sender, ok := session.(sshRequestSender); ok {
		for _, pair := range pairs {
			if _, err := sender.SendRequest("env", false, sshEnvPayload(pair[0], pair[1])); err != nil {
				return err
			}
		}

		return nil
	}

	var errs []error
	for _, pair := range pairs {
		if err := session.Setenv(pair[0], pair[1]); err != nil {
			errs = append(errs, err)
		}
	}

	return errors.Join(errs...)
}

// sshEnvPayload encodes an RFC 4254 §6.4 env request payload: the name and
// the value, each as an SSH string (uint32 length, then the bytes).
func sshEnvPayload(name, value string) []byte {
	payload := make([]byte, 0, 8+len(name)+len(value))
	payload = binary.BigEndian.AppendUint32(payload, uint32(len(name)))
	payload = append(payload, name...)
	payload = binary.BigEndian.AppendUint32(payload, uint32(len(value)))
	payload = append(payload, value...)

	return payload
}

// ClassifySSHEnv is ClassifyRequestHeaders for an SSH session: it reads
// LC_FLY_CLIENT_INTERACTIVE, LC_FLY_CLIENT_AGENT, and LC_FLY_CLIENT_CI from
// the variables the client sent and returns the same bounded labels.
// Environment names are case-sensitive.
func ClassifySSHEnv(env map[string]string) RequestClassification {
	return classifyRequestValues(
		env[sshEnvName(DefaultHeaderPrefix, "INTERACTIVE")],
		env[sshEnvName(DefaultHeaderPrefix, "AGENT")],
		env[sshEnvName(DefaultHeaderPrefix, "CI")],
	)
}
