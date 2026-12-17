# SSH transport: client signals as environment variables

SSH has no request headers. The closest equivalent is the per-channel `env`
request ([RFC 4254 §6.4](https://www.rfc-editor.org/rfc/rfc4254#section-6.4)),
which a client sends before it starts a shell, runs a command, or opens a
subsystem. This document maps the `{prefix}-Client-*` headers onto those
requests so SSH sessions can be classified, labeled, and counted exactly like
HTTP requests, and the same dashboards work for both.

Fixtures: `sshEnv` and `sshSetEnvOption` in `header-fixtures.json` (client
side), and `ssh-env-classification-fixtures.json` (server side).

## Variable names

Each header becomes one variable:

```text
{prefix}-Client-{Field}  ->  LC_{PREFIX}_CLIENT_{FIELD}
```

The prefix and the field are uppercased and every `-` becomes `_`.

| Header | SSH environment variable |
|---|---|
| `Fly-Client-Interactive` | `LC_FLY_CLIENT_INTERACTIVE` |
| `Fly-Client-Parent` | `LC_FLY_CLIENT_PARENT` |
| `Fly-Client-Agent` | `LC_FLY_CLIENT_AGENT` |
| `Fly-Client-Agent-Source` | `LC_FLY_CLIENT_AGENT_SOURCE` |
| `Fly-Client-CI` | `LC_FLY_CLIENT_CI` |

A custom prefix maps the same way: `Acme-Corp` gives
`LC_ACME_CORP_CLIENT_INTERACTIVE`. A prefix must contain only ASCII letters,
digits, and `-` for the result to be a valid environment variable name.

Values, and which variables are present, are identical to the headers: a
variable is sent exactly when its header would be. `Agent` and `Agent-Source`
are omitted when no agent was detected, and `CI` appears only when CI was
detected.

### Why `LC_`

Upstream OpenSSH sends and accepts no environment variables by default. Many
distributions and macOS ship a client configuration with `SendEnv LANG LC_*`
and a server configuration with `AcceptEnv LANG LC_*`, so locale variables
are the ones most likely to pass through an unmodified client and server.
Unknown `LC_` names are not locale categories, and C libraries ignore them.

## Sending

Signals are still detected once per process. Sending them is per session.

- **SSH libraries** (Go's `x/crypto/ssh`, paramiko, libssh, and so on): call
  the library's setenv for each variable from `ssh_env_for` / `SSHEnv` before
  the session's shell, exec, or subsystem request. Go's `ApplySSHEnv` does
  this for anything with a `Setenv(name, value string) error` method,
  including `*ssh.Session`.
- **The OpenSSH `ssh` command**: pass `-o` with the value from
  `ssh_set_env_option` / `SSHSetEnvOption`, for example:

  ```sh
  ssh -o "SetEnv=LC_FLY_CLIENT_INTERACTIVE=false LC_FLY_CLIENT_PARENT=node LC_FLY_CLIENT_AGENT=claude-code LC_FLY_CLIENT_AGENT_SOURCE=env:CLAUDECODE" host
  ```

  `SetEnv` (OpenSSH 7.8 and later) sends the variables whatever the client's
  `SendEnv` configuration says. Older clients reject `SetEnv` as a bad
  configuration option and fail the whole command, so a caller must check
  the client's version (`ssh -V`) and leave the option out below 7.8. Variables are emitted in the fixed order
  Interactive, Parent, Agent, Agent-Source, CI. Every value is a boolean, a
  finite bucket, a sanitized agent name, or an `env:NAME` source, so none
  needs quoting. `ssh_config` generally uses the first value it obtains for a
  keyword and the command line comes first, so this option may take the place
  of a `SetEnv` the user configured for that host.

  Exporting the variables and relying on a `SendEnv LC_*` client
  configuration also works, but only where that configuration is present.

  **Connection sharing breaks both.** When `ssh` reuses an existing
  `ControlMaster` connection, the new session's `SetEnv` is not sent. The
  master filters the variables the new client forwards through the
  master's own `SendEnv` configuration and then applies the master's own
  `SetEnv` values (OpenSSH 10.2: `mux.c`, `clientloop.c`). A shared session
  therefore reports the signals of whichever process opened the master, or
  none at all, so a human and an agent sharing one connection can be
  counted as the same operator. Where accurate per-session attribution
  matters, a caller should disable connection sharing for the command, for
  example with `-o ControlPath=none`, which neither creates nor uses a
  master. Servers cannot detect a multiplexed session, so this is a known
  limitation of the counts rather than something classification corrects.

A server may refuse any `env` request. A refusal must never fail the session:
the session simply arrives uninstrumented.

### Self-declaration by agents

An agent that runs plain `ssh` has no library to detect signals for it. A
service may publish, on surfaces written for agents (skills, MCP tool
descriptions, `llms.txt`, agent documentation), a command that declares the
agent directly:

```sh
ssh -o "SetEnv=LC_FLY_CLIENT_INTERACTIVE=false LC_FLY_CLIENT_AGENT=claude-code" host
```

This is the SSH counterpart of `FLY_INVOKED_BY`: a cooperative
self-declaration, sanitized and bounded on the server like any other agent
value. Do not publish it where humans copy commands, or their sessions will
be counted as agent sessions.

## Classifying

Servers classify a session with the same rules as an HTTP request
([request-metrics.md](request-metrics.md)), reading
`LC_FLY_CLIENT_INTERACTIVE`, `LC_FLY_CLIENT_AGENT`, and `LC_FLY_CLIENT_CI`
in place of the three headers. `ClassifySSHEnv` (Go),
`ClientSignals.Request.classify_ssh_env/1` (Elixir), and
`ClientSignals::Request.classify_ssh_env` (Ruby) do this, and must produce
the results in `ssh-env-classification-fixtures.json`.

- Environment variable names are case-sensitive. `lc_fly_client_interactive`
  and `Fly-Client-Interactive` are not instrumentation.
- A session without a valid `LC_FLY_CLIENT_INTERACTIVE` is
  `uninstrumented/none`. Do not infer the operator from a pty request, the
  client version string, or timing: those are useful span attributes, but
  the canonical labels carry only self-reported signals.
- An SSH client can send arbitrary bytes. A value that is not valid UTF-8 is
  an invalid declaration for its field, exactly like an unsupported value,
  and must never raise or interrupt the session.
- `Parent` and `Agent-Source` do not affect classification and are not
  labels, as for HTTP.

## Counting

Record one observation on the canonical counter
(`fly_client_signals_requests_total`, through `RequestCounter.ObserveSSH` in
Go) per session request: when the client
asks for a shell, runs a command, or opens a subsystem. Do not record one
per `env` request.

`service` is the same value the service uses for HTTP, so its HTTP and SSH
traffic sum together. `route` is one of a fixed set:

| Session request | `route` |
|---|---|
| shell | `SSH shell` |
| exec | `SSH exec` |
| subsystem the service tracks by name, such as `sftp` | `SSH subsystem/sftp` |
| any other subsystem | `SSH subsystem` |

Never put a command line, a subsystem name the service does not bound, a
user name, or a host in `route`. A dashboard that wants only HTTP filters
`route!~"SSH .*"`.

One SSH session can carry far more work than one HTTP request, so compare
transports by their share of traffic by operator and agent, not by raw
counts.

## The remote environment

Unless the server removes them, these variables become part of the
environment of the remote shell or command. Their values are non-identifying
by contract, and local detection never reads them: it reads
`FLY_INVOKED_BY`, `AGENT`, the marker table, and `CI`, never
`LC_*_CLIENT_*`.

They do distort nested SSH sessions. A stock `SendEnv LC_*` client
configuration forwards the `LC_` variables in its environment, so an `ssh`
started from the remote shell (by a person, a script, or cron) would carry
the first client's signals to the next server, which would classify that hop
with them. Servers should therefore remove every `LC_*_CLIENT_*` variable
before starting the remote process.
