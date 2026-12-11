package clientsignals

import (
	"errors"
	"testing"
)

type sshEnvFixture struct {
	Name            string            `json:"name"`
	Prefix          string            `json:"prefix"`
	Signals         fixtureSignals    `json:"signals"`
	SSHEnv          map[string]string `json:"sshEnv"`
	SSHSetEnvOption string            `json:"sshSetEnvOption"`
}

type sshEnvClassificationFixture struct {
	Name string            `json:"name"`
	Env  map[string]string `json:"env"`
	Want struct {
		Operator string `json:"operator"`
		Agent    string `json:"agent"`
	} `json:"want"`
}

func (f fixtureSignals) signals() Signals {
	return Signals(f)
}

func TestSSHEnv_SharedFixtures(t *testing.T) {
	var fixtures []sshEnvFixture
	readSpecFixture(t, "header-fixtures.json", &fixtures)

	for _, fixture := range fixtures {
		t.Run(fixture.Name, func(t *testing.T) {
			signals := fixture.Signals.signals()

			if got := signals.SSHEnvWithPrefix(fixture.Prefix); !equalStringMap(got, fixture.SSHEnv) {
				t.Fatalf("SSHEnvWithPrefix() = %+v, want %+v", got, fixture.SSHEnv)
			}
			if got := signals.SSHSetEnvOptionWithPrefix(fixture.Prefix); got != fixture.SSHSetEnvOption {
				t.Fatalf("SSHSetEnvOptionWithPrefix() = %q, want %q", got, fixture.SSHSetEnvOption)
			}
			if fixture.Prefix == DefaultHeaderPrefix {
				if got := signals.SSHEnv(); !equalStringMap(got, fixture.SSHEnv) {
					t.Fatalf("SSHEnv() = %+v, want %+v", got, fixture.SSHEnv)
				}
				if got := signals.SSHSetEnvOption(); got != fixture.SSHSetEnvOption {
					t.Fatalf("SSHSetEnvOption() = %q, want %q", got, fixture.SSHSetEnvOption)
				}
			}
		})
	}
}

type fakeSSHSession struct {
	env     map[string]string
	failOn  string
	attempt []string
}

func (s *fakeSSHSession) Setenv(name, value string) error {
	s.attempt = append(s.attempt, name)
	if name == s.failOn {
		return errors.New("rejected")
	}
	s.env[name] = value

	return nil
}

func TestApplySSHEnv_SetsEveryVariable(t *testing.T) {
	signals := Signals{Interactive: false, Parent: "node", Agent: "claude-code", AgentSource: "env:CLAUDECODE", CI: true}
	session := &fakeSSHSession{env: map[string]string{}}

	if err := signals.ApplySSHEnv(session); err != nil {
		t.Fatalf("ApplySSHEnv() error = %v", err)
	}
	if !equalStringMap(session.env, signals.SSHEnv()) {
		t.Fatalf("session env = %+v, want %+v", session.env, signals.SSHEnv())
	}
}

func TestApplySSHEnv_ContinuesPastRejectedVariables(t *testing.T) {
	signals := Signals{Interactive: true, Parent: "shell"}
	session := &fakeSSHSession{env: map[string]string{}, failOn: "LC_FLY_CLIENT_INTERACTIVE"}

	err := signals.ApplySSHEnv(session)
	if err == nil {
		t.Fatal("ApplySSHEnv() error = nil, want the rejection")
	}
	if got := session.env["LC_FLY_CLIENT_PARENT"]; got != "shell" {
		t.Fatalf("LC_FLY_CLIENT_PARENT = %q, want shell (a rejected variable must not stop the rest)", got)
	}
}

func TestClassifySSHEnv_SharedFixtures(t *testing.T) {
	t.Parallel()

	var fixtures []sshEnvClassificationFixture
	readSpecFixture(t, "ssh-env-classification-fixtures.json", &fixtures)

	for _, fixture := range fixtures {
		fixture := fixture
		t.Run(fixture.Name, func(t *testing.T) {
			t.Parallel()

			want := RequestClassification{Operator: fixture.Want.Operator, Agent: fixture.Want.Agent}
			if got := ClassifySSHEnv(fixture.Env); got != want {
				t.Fatalf("ClassifySSHEnv() = %#v, want %#v", got, want)
			}
		})
	}
}

type fakeSSHRequestSession struct {
	fakeSSHSession
	requests []string
}

func (s *fakeSSHRequestSession) SendRequest(name string, wantReply bool, payload []byte) (bool, error) {
	if name != "env" || wantReply {
		return false, errors.New("unexpected request")
	}
	s.requests = append(s.requests, string(payload))

	return false, nil
}

func TestApplySSHEnv_SendsEnvRequestsWithoutWaitingForReplies(t *testing.T) {
	signals := Signals{Interactive: true, Parent: "shell"}
	session := &fakeSSHRequestSession{fakeSSHSession: fakeSSHSession{env: map[string]string{}}}

	if err := signals.ApplySSHEnv(session); err != nil {
		t.Fatalf("ApplySSHEnv() error = %v", err)
	}
	if len(session.attempt) != 0 {
		t.Fatalf("Setenv called %d times, want 0 when SendRequest is available", len(session.attempt))
	}
	want := []string{
		"\x00\x00\x00\x19LC_FLY_CLIENT_INTERACTIVE\x00\x00\x00\x04true",
		"\x00\x00\x00\x14LC_FLY_CLIENT_PARENT\x00\x00\x00\x05shell",
	}
	if len(session.requests) != len(want) {
		t.Fatalf("requests = %q, want %q", session.requests, want)
	}
	for i := range want {
		if session.requests[i] != want[i] {
			t.Fatalf("request %d = %q, want %q", i, session.requests[i], want[i])
		}
	}
}
