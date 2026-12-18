# Plan: ssh tool, MCP server, Landlock

Goal: Augur can do more (ssh to your machines, run inside OpenCode) without
giving up control. Every new capability follows the same rules as the old
ones: typed arguments, exact allowlists in the Nix config, limits enforced by
the kernel, fail closed.

Order: limits → ssh → MCP → Landlock. Each step is usable on its own.

## Status (Dec 2026)

All four are built, tested and Edil-clean (except the old `Tokens` false
positive in `scan.go`), one commit each.

| Part | Verified here | Still to verify on your machines |
|---|---|---|
| Limits | process-group path, setsid escape, WaitDelay, fork loop, cgroup kill | pids/memory/cpu controllers and the systemd scope wrapper (no systemd here) |
| ssh | direct mode against a real `sshd`; gate through a real `sshd` as a non-root user: limits, refusals, timeout with a setsid child, interactive login refused | a NixOS server with `mkGate` |
| MCP | protocol, tools, elicitation, busy/ping while asking, end to end as a child process | OpenCode V2: MCP tool names in permission rules, elicitation support |
| Landlock | kernel ABI 7: reads, writes, children, no_new_privs; scans, MCP and `go vet` under the lock | your kernel; tools outside the store need `sandbox.read` |

* * *

## 1. ssh

### What the model sees

| Tool | Arguments | Does |
|---|---|---|
| `ssh_commands` | none | Lists hosts, their commands, parameters and whether each one asks first |
| `ssh_run` | `host`, `command`, `params` | Runs one configured command on one configured host |

Trusted repos only, like `http_get` and `ping`. The model never writes a
command line: it picks a host and a command name, and fills parameters that
must match the regex you wrote.

### Config

```nix
ssh.hosts.nas = {
	address = "nas.local";
	user = "augur";                          # a dedicated user: see "Server side"
	port = 22;
	identity = "/home/vicente/.ssh/augur_nas";  # path only, never the key; outside the store
	known_hosts = "/home/vicente/.ssh/known_hosts";
	gate = true;                             # the server runs augur-gate (recommended)
	timeout_s = 20;                          # killed on the server after this
	procs = 32;                              # direct mode only: the gate has its own
	memory_mb = 512;                         # direct mode only
	commands = {
		disk = { run = [ "df" "-h" ]; approve = "allow"; };
		logs = {
			run = [ "journalctl" "-u" "{unit}" "-n" "200" "--no-pager" ];
			params.unit = "[a-z0-9@._-]+";
			# approve defaults to "ask"
		};
	};
};
```

- Hosts and commands are exact names. No patterns, nothing added at runtime.
- `{name}` is a parameter. It replaces one whole word and its value must
  match the regex (anchored), use only `A-Z a-z 0-9 @ % + = : , . / _ -`, and
  not start with `-` (no option injection).
- `approve`: `allow` runs it, `ask` asks you every time (denied when nobody
  is watching). Default `ask`.
- A config error (unknown parameter, bad regex, key in the Nix store) stops
  Augur before the first call.

### The connection

The real `ssh` from the flake, with fixed options:

`-F /dev/null` (your `~/.ssh/config` never applies: no ProxyCommand,
LocalCommand or ControlPersist), `BatchMode=yes`, `ConnectTimeout=10`,
`ServerAliveInterval=5`, `ServerAliveCountMax=2`, `StrictHostKeyChecking=yes`
with your `known_hosts` only, `IdentitiesOnly=yes` with the configured key,
`IdentityAgent=none`, no agent/X11/port forwarding, `ControlMaster=no`,
`PermitLocalCommand=no`, `RequestTTY=no`, `UpdateHostKeys=no`.

The local side runs in the call's cgroup like every other program, with a
timeout a little longer than the remote one.

### Server side: why this protects the server

Your local cgroups cannot reach a remote machine, and killing the local `ssh`
does not kill what it started there (without a terminal, nothing sends it a
signal). So the limit must be applied on the server.

**Gate mode (recommended).** A dedicated key whose `authorized_keys` line
forces `augur-gate`:

```
command="/nix/store/...-augur-gate/bin/augur-gate",restrict ssh-ed25519 AAAA... augur
```

- Augur sends only `logs unit=nginx`. The gate looks the name up in its own
  config, checks the parameters again, builds the argv itself and runs it:
  no shell, own process group, `nice 19`, idle IO class, `RLIMIT_NPROC`,
  `RLIMIT_AS`, a timeout that kills the whole group, killed if the gate dies.
- The server decides. Even a compromised Augur, or someone with the key, can
  only run what the server's gate config lists. `restrict` turns off
  forwarding, PTY and agent on the server too.
- One definition: `augur.lib.mkGate { commands = ...; limits = ...; }` takes
  the same `commands` attrset as the client, so they never drift.

**Direct mode (`gate = false`).** For a box where you cannot install the gate.
Augur sends `timeout -k 5 20 nice -n 19 ionice -c 3 prlimit --nproc=32
--as=... df -h`. It needs coreutils and util-linux on the server, every word
must be in the safe set (it goes through the remote shell), and the server
trusts the client: weaker, but still bounded.

`RLIMIT_NPROC` counts every process of the user, which is why the user must be
dedicated: on your own account the limit would block your sessions. The user
needs a real shell (sshd runs the forced command through it) and must not be
root: the limits would not apply, so the gate refuses root.

### Not in v1

- Jump hosts (`ProxyJump`): later, as a reference to another configured host.
- Runtime grants: `request_access` cannot add hosts or commands. The model can
  propose one with `note kind=change`, you add it to Nix.
- File copies (`scp`/`sftp`): not needed for a scout.

* * *

## 2. `augur mcp`

Augur as a tool server over stdio, so OpenCode (or Claude, or your harness)
drives it and Augur still enforces everything.

```
augur mcp [repo]    # repo defaults to the current directory; local paths only
```

- JSON-RPC 2.0, one message per line. `initialize`, `ping`, `tools/list`,
  `tools/call`; notifications are ignored, unknown methods get `-32601`.
- `tools/list` returns the same tools as a scan, with their JSON schemas:
  trusted-only tools only in trusted repos.
- Each call runs through the same `tools.Call`: scope, allowlists, cgroup per
  program, plan file, audit log (`runs/<id>.jsonl`).
- Approvals (`request_access`, ssh commands with `ask`) go to the client as an
  MCP elicitation when it supports one; otherwise they are denied and recorded
  in the plan, as in an unattended scan.
- No model and no API key in this mode: the client's model does the thinking.
- stdout carries protocol only; warnings go to stderr.
- The scope wrapper keeps every limit except the run time limit (an MCP server
  lives as long as the client session).

OpenCode V2, an "augur" mode next to build and plan:

```jsonc
"mcp": { "servers": { "augur": { "type": "local", "command": ["augur", "mcp"] } } },
"agents": { "augur": {
	"mode": "primary",
	"system": "Use only the augur tools. Record everything in the plan through them.",
	"permissions": [
		{ "action": "*", "resource": "*", "effect": "deny" },
		{ "action": "augur_*", "resource": "*", "effect": "allow" }
	]
}}
```

To check on first use: how V2 names MCP tools in permission rules (the
`augur_*` line), and whether its Tab cycle includes custom primary agents.

* * *

## 3. Landlock: confine Augur itself

The programs Augur runs are confined by cgroups, but Augur's own process could
still read or write anything your user can. Landlock (kernel 5.13+, no root)
limits the file system for Augur and, by inheritance, everything it starts.

Applied once the run is set up (config read, key read, repo fetched, plan
opened), before the first model or tool call:

| Access | Paths |
|---|---|
| read + execute | `/nix/store`, `/run`, `/etc`, `/usr`, `/bin`, `/lib*`, `/sbin`, `/proc`, `/sys` |
| read | the repo, `paths.allow`, `~/.config/go`; trusted: `~/.gitconfig`, `~/.config/git`; ssh: each key and `known_hosts` |
| read + execute (extra) | `sandbox.read`: for tools outside the store, such as a Go toolchain in your home |
| read + write | the plan/state dir, the call cgroups, a private `TMPDIR` made for the run, `GOCACHE`, `GOMODCACHE`, `/dev` files (no creation), `sandbox.write`; trusted: the repo's `.git` (for `git_fetch`) |
| nothing | the rest of your home: other keys, browser profiles, tokens in `~/.config` |

- `no_new_privs` is set first: nothing Augur starts can gain privileges.
- All threads are restricted (`AllThreadsSyscall`), so Augur is built with
  `CGO_ENABLED=0`.
- No Landlock (old kernel, disabled LSM): Augur refuses to start unless
  `sandbox.allow_no_landlock = true`, like the cgroup rule.
- If a tool needs a path the table misses, it fails with "permission denied",
  and the fix is a `sandbox.read`/`sandbox.write` entry in Nix.
- The lock cannot be widened during a run, so `request_access kind=path` is
  recorded in the plan for the next run instead of being asked.

Not covered: network (Landlock can filter TCP ports, not hosts; the
allowlists stay in Augur), and `/proc` of your other processes is still
readable.

* * *

## Testing

| Part | How |
|---|---|
| ssh | Unit tests for parsing, validation and the wire format; an end-to-end test against a local `sshd` on a random port with a throwaway key, in gate and direct mode, including a timeout that must leave nothing running on the "server" |
| Gate | Limits applied, process group killed on timeout, unknown command and bad parameter refused |
| MCP | Pipe-driven test: initialize, list, call, an approval answered and refused, malformed JSON, unknown method |
| Landlock | The test binary re-executes itself, restricts itself, and checks that reads/writes outside the rules fail, for Augur and for a child process |
