# Augur

Read-only scout for Go repos. Augur explores a repo with a model, and writes what it learns, the bugs it finds (with proof) and its questions into a plan file outside the repo. It never changes the repo.

The design is in [SPEC.md](SPEC.md). In short: no shell; every tool builds its own command line; untrusted repos get hardened git and no network; every finding's quoted code is checked against the file before it is recorded.

* * *

## Install

In your system flake:

```nix
inputs.augur.url = "github:Quierounnombre/go-Augur";
inputs.augur.inputs.nixpkgs.follows = "nixpkgs";

# in your packages
(augur.lib.mkAugur {
	config = {
		model = { base_url = "https://openrouter.ai/api/v1"; name = "anthropic/claude-sonnet-5.5"; };
		trusted = [ "/home/vicente/code/janus" ];
		http.allow = [ "pkg.go.dev" ];
		ping.allow = [ ];
		limits.steps = 50;
	};
	# optional: limits of the systemd scope the whole run lives in
	scope = { tasks = 256; memory = "4G"; cpu = "200%"; };
})
```

The config is baked into the binary: change it, rebuild. Every unset field has a default (see `internal/config/defines.go`). The tools Augur runs (`git`, `rg`, `tree`, `curl`, `ping`, `go`, `edil`) come from the same flake.

## Use

```
augur init                                   # store the API key (hidden prompt, or piped on stdin)
augur scan ~/code/janus                      # map the project, look for probable bugs
augur scan ~/code/janus --task "token revocation" --context notes.md
augur scan https://github.com/owner/repo     # cloned shallow into ~/.cache/augur/repos
augur mcp ~/code/janus                       # serve the tools to an MCP client (OpenCode, Claude) on stdio
```

Output:

```
plan:  ~/.local/state/augur/janus-1a2b3c4d/plan.md
audit: ~/.local/state/augur/janus-1a2b3c4d/runs/20261125T081500Z.jsonl
steps: 23, tokens: 184213, ended: done
```

Exit codes: `0` done, `1` error, `2` a limit ended the run (the plan is still written).

## Confinement

Nothing Augur starts can outlive its call or take the machine down:

- **Whole run:** the wrapper starts Augur in its own systemd user scope (`TasksMax`, `MemoryMax`, no swap, `CPUQuota`, low CPU and IO weight). The scope is killed after `run_timeout_s` + 5 min whatever happens inside, and Augur stops itself at `run_timeout_s`.
- **Each program:** its own cgroup inside the scope (`limits.procs`, `limits.memory_mb`, `limits.cpu_percent`, no swap, OOM kills the whole call). When the program exits or times out, everything in that cgroup is killed, including children that detached with `setsid`. The model is told which limit killed a call.
- **Always:** own process group, killed with Augur (`SIGKILL` on parent death), output pipes never block Augur, git never starts auto gc, maintenance or fsmonitor.
- **Augur itself (Landlock):** once a run is set up, Augur and everything it starts can reach only the system (read, execute), the repo and `paths.allow` (read), its plan/state dir, a private `TMPDIR`, the Go caches and its cgroups (write). The rest of your home is out of reach. `sandbox.read` (read and execute) and `sandbox.write` add paths when a tool needs more.

Without a delegated cgroup (started without the wrapper, a container) Augur refuses to start. `sandbox.allow_no_cgroup = true` runs it with process groups only, with a warning: no resource limits, and a program that calls `setsid` can survive. The same goes for Landlock (kernel 5.13+) and `sandbox.allow_no_landlock`. Augur must be built with `CGO_ENABLED=0` (the flake does), or the lock cannot cover every thread and Augur refuses to start.

Check the limits on your machine (the test binary must be alone in its scope):

```
go test -c -o /tmp/runner.test ./internal/runner
systemd-run --user --scope -p Delegate=yes /tmp/runner.test -test.v
```

## ssh

The model runs only commands you named, on hosts you named, and the limit is enforced on the server: killing the local `ssh` does not stop what it started there.

```nix
ssh.hosts.nas = {
	address = "nas.local";
	user = "augur";                          # dedicated user, real shell, never root
	identity = "/home/vicente/.ssh/augur_nas";  # path only, outside the store
	known_hosts = "/home/vicente/.ssh/known_hosts";
	gate = true;
	timeout_s = 20;
	commands = {
		disk = { run = [ "df" "-h" ]; approve = "allow"; };
		logs = { run = [ "journalctl" "-u" "{unit}" "-n" "200" "--no-pager" ]; params.unit = "[a-z0-9@._-]+"; };
	};
};
```

- `ssh_commands` lists what the model may run; `ssh_run` runs one. `{unit}` must match its regex and use only safe characters. `approve` is `ask` unless you say `allow`.
- **Gate mode** (`gate = true`): on the server, the key is locked to `augur-gate`, built by `augur.lib.mkGate { commands = <same attrset>; limits = { timeout_s = 20; procs = 32; memory_mb = 512; }; }`:

	```
	command="/nix/store/...-augur-gate/bin/augur-gate",restrict ssh-ed25519 AAAA... augur
	```

	The gate runs only its own list, without a shell, at nice 19 and idle IO, with process and memory limits, kills the whole tree on timeout (setsid children too), and refuses root and interactive logins.
- **Direct mode** (`gate = false`): Augur sends `timeout -k 5 20 nice -n 19 ionice -c 3 prlimit --nproc=32 --as=... <command>`. Every word must be shell-safe, and the server needs coreutils and util-linux.

## OpenCode

An "augur" mode next to build and plan, with Augur doing every tool call (OpenCode V2 config):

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

Augur sends its rules and the current plan to the client when it connects. Approvals reach you through the client when it supports MCP elicitation; otherwise they are denied and recorded in the plan. To check on first use: how V2 names MCP tools in permission rules (the `augur_*` line).

## The plan

- **Learned**, **Findings**, **Questions**, **Access requests**, **Proposed changes**, one file per repo.
- Findings are `suspected` (no evidence) or `evidenced` (every quote matched the code). Augur never runs code, so `confirmed` is set later, outside it.
- Answer questions under `- Answer:` in the file; the next scan reads them.
- Tick `[x]` on a proposed change to approve it.
- When the model asks for access beyond its limits, you are asked on the terminal (unattended runs deny). Each request is recorded with the Nix line that would make it permanent.

## Develop

```
nix develop
go test ./...
go vet -vettool=$(command -v edil) ./...
nix flake check        # tests and Edil
```

The system prompt starts with OpenCode's Explore agent prompt, used under its MIT license (`internal/prompt/OPENCODE_LICENSE`).
