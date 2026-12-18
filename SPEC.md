# Augur — spec v1

Read-only scout for the AI harness. Explores one repo, records what it learned, findings with their proof, and open questions, and proposes changes for approval. It never changes the repo.

* * *

## Principles

1. **Read-only by construction.** Safety comes from what the binary can do, not from the prompt. There is no shell and no general write.
2. **Allowlists, never blocklists.** The model never writes a command line. Each tool takes typed inputs and Augur builds the exact argv.
3. **Parity with the user.** In trusted repos Augur runs the same binaries and git aliases Vicente runs, so both see the same output.
4. **Finding + Proof = truth.** A finding without proof is only a suspicion.
5. **Reproducible.** Binary, tools and config come from one Nix build.
6. **Everything is auditable.** Every model call, tool call and result is logged.

* * *

## Commands

```
augur scan <repo> [--task "focus on token revocation"] [--context notes.md ...]
```

- `<repo>`: a local path, or a git URL. URLs are cloned shallow, with hardened git, into `~/.cache/augur/repos/<host>/<owner>/<name>`; later scans fetch instead of re-cloning.
- `--task`: what to focus on. Without it: map the project and look for probable bugs.
- `--context`: files given to the model up front (design notes, docs). Repeatable; read-only; same secret denylist.

```
augur init
```

Asks for the API key at a hidden prompt and writes it to `~/.config/augur/key` (mode `600`). The key is never a command-line argument: arguments leak into shell history and `/proc`. Settings need no init; `mkAugur` ships the defaults.

Reserved for later: `augur runs` (past runs, tokens, cost), `augur show` (print a plan), `augur grant` (manage recorded permission requests), `augur trust <repo>` (print the Nix line that trusts a repo; it never edits the config).

```
augur mcp [repo]
```

Serves the same tools to an MCP client on stdio (JSON-RPC 2.0, one message per line): `initialize` (with Augur's rules and the current plan as instructions), `ping`, `tools/list`, `tools/call`. Local repos only; no model and no API key. Approvals go to the client as elicitations, or are denied and recorded when it cannot ask.

Exit codes: `0` finished, `1` error, `2` stopped by a limit (plan still written).

* * *

## Configuration (Nix)

The flake exports `mkAugur`, which renders the config into the store and wraps the binary with it, so a config change is a rebuild:

```nix
augur.lib.mkAugur {
	config = {
		model = { base_url = "https://openrouter.ai/api/v1"; name = "..."; };
		trusted = [ "/home/vicente/code/janus" "https://github.com/Quierounnombre/go-Edil" ];
		http.allow = [ "pkg.go.dev" "github.com" ];
		ping.allow = [ "janus.local" ];
		paths.allow = [ ];  # extra readable directories outside the repo
		git.aliases = [ "l" "lol" "s" "sb" "b" "r" ];
		limits = { steps = 50; tool_output_lines = 2000; tool_output_kb = 50; model_timeout_s = 120; tool_timeout_s = 30; analysis_timeout_s = 300; tokens = 500000; run_timeout_s = 1800; procs = 64; memory_mb = 2048; cpu_percent = 100; };
		sandbox.allow_no_cgroup = false;  # true: process groups only, no resource limits
	};
	scope = { tasks = 256; memory = "4G"; cpu = "200%"; cpuWeight = 20; ioWeight = 20; };
}
```

`curl`, `ping`, `git`, `rg`, `tree`, `go` and `edil` are pinned by the same flake.

Secrets never enter the Nix store (it is world-readable). The API key is read, in order, from `AUGUR_API_KEY`, the file in `AUGUR_API_KEY_FILE` (agenix, sops), or `~/.config/augur/key` written by `augur init`.

* * *

## Trust modes

A repo is **trusted** only when its resolved path or full URL is listed exactly in `trusted`. No patterns: each repo is added deliberately, never automatically. Anything else is **untrusted**. No flag needed.

| | Trusted | Untrusted |
|---|---|---|
| File tools | ✅ | ✅ |
| Git | user's gitconfig and allowed aliases | built-in fixed commands, hardened |
| `git_status` | ✅ | ❌ (status can run clean filters from the repo's config) |
| `edil`, `vet` | ✅ | ❌ (compiling runs repo code paths) |
| `http_get`, `ping` | ✅ | ❌ |

Always on in both modes: no shell, no writes except the plan, the scope rules, the secret denylist, the limits.

Hardened git: `GIT_CONFIG_GLOBAL=/dev/null`, `GIT_CONFIG_NOSYSTEM=1`, `-c core.hooksPath=/dev/null`, `--no-pager`, `--no-ext-diff --no-textconv` where they apply; `blame` reads `HEAD`, never the working tree. Every git call runs with `GIT_OPTIONAL_LOCKS=0` and `GIT_TERMINAL_PROMPT=0`, and with `-c core.fsmonitor=false -c gc.auto=0 -c maintenance.auto=false` in both modes, so git never starts anything that outlives the call.

* * *

## Scope and permissions

- Augur is locked to the repo it was started on. Every path is resolved (symlinks included) and must stay inside it.
- Always denied, no grant can unlock them: `.env*` (except `.env.example`), `*.pem`, `*.key`, `*.p12`, `*.pfx`, SSH keys (`id_rsa*`, `id_dsa*`, `id_ecdsa*`, `id_ed25519*`; not every `id_*`, which would hide files like `id_mapper.go`), `.git/` internals. `grep` excludes the same files from searches (including `.env.example`).
- Git-ignored files are invisible to `tree` and `glob`.
- Going further (a path outside the repo, a host not in `ping.allow`, a domain not in `http.allow`) needs `request_access`:
	1. The model calls `request_access(kind, target, reason)`.
	2. Augur pauses and asks: allow for this run, or deny.
	3. Allowed or denied, the request is recorded in the plan with the exact Nix lines that would make it permanent. The Nix config stays the only source of truth.
	4. Unattended runs deny automatically and record the request.

* * *

## Tools

The model supplies only the inputs listed. Paths always go after `--`.

### Files

| Tool | Input | Behavior |
|---|---|---|
| `tree` | dir, depth | `tree --gitignore --noreport -L depth -- dir`; depth 1 is a plain listing |
| `glob` | pattern | files matching a name pattern (`**/*_test.go`) |
| `grep` | pattern, path?, include? | `rg` with fixed flags; ripgrep's ignore rules apply |
| `read` | file, offset?, limit? | numbered lines, max `tool_output_lines` per call; truncation message says how to continue |

### Plan

| Tool | Input | Behavior |
|---|---|---|
| `note` | section, text | appends to Learned, Questions or Proposed changes |
| `finding` | see Proof | appends a finding; Augur verifies its quotes first |
| `request_access` | kind, target, reason | see Scope and permissions |

These are the only writes, and they only touch the plan.

### Git

| Tool | Input | Trusted argv | Untrusted argv |
|---|---|---|---|
| `git_log` | path?, max, graph? | `git l -n N -- path` (`lol` with graph) | `git log --oneline -n N -- path` |
| `git_status` | — | `git sb` | ❌ |
| `git_branches` | — | `git b` | `git branch --list -a` |
| `git_remotes` | — | `git r` | `git remote` (names only: URLs can embed tokens) |
| `git_blame` | file, from, to | `git blame -L from,to -- file` | same, hardened |
| `git_diff` | ref1, ref2, path? | `git diff ref1 ref2 -- path` | same, hardened |
| `git_fetch` | remote (already configured) | `git fetch remote` | ❌ |

An alias is used only when it is in `git.aliases` and defined in the user's gitconfig; otherwise the built-in command runs. Refs must not start with `-` and must name a commit (`git rev-parse --verify --end-of-options REF^{commit}`). Add, commit, branch creation, checkout, pull, merge and push do not exist as tools.

### Analysis (trusted only)

| Tool | Behavior |
|---|---|
| `edil` | `go vet -vettool=<edil> ./...`; returns count per rule plus the first findings |
| `vet` | `go vet ./...`; same summary |

Both run with `GOTOOLCHAIN=local`: a repo's `go.mod` cannot make the `go` command download and run another toolchain; the pinned Go is used or the call fails.

### Network (trusted only)

| Tool | Input | Argv |
|---|---|---|
| `http_get` | URL | `curl -q -sS --noproxy '*' --proto =https --max-redirs 0 --max-time 10 --max-filesize 1000000 --resolve HOST:443:IP -D - -- URL` |
| `ping` | host | `ping -c 1 -W 2 -- IP` |

Before running `http_get`: the host must be allowed exactly (no implied subdomains); Augur resolves it, picks a public address (private, loopback, link-local, CGNAT and reserved ranges are refused) and pins it with `--resolve`. `--noproxy` matters: through a proxy, the proxy would resolve the name again and undo the pinning. `ping` pins the resolved address too, but allows private ones: its list holds the user's own machines. A redirect is returned to the model as text; following it is a new, fully checked `http_get`. `govulncheck` is out of v1; revisit after a manual trial on Janus.

### Remote (trusted only)

| Tool | Input | Does |
|---|---|---|
| `ssh_commands` | none | Lists configured hosts, their commands, parameters and approval |
| `ssh_run` | host, command, params | `ssh -F /dev/null -o BatchMode=yes ... -i KEY -p PORT -l USER -- ADDRESS LINE` |

`LINE` is `name k=v` for `augur-gate`, or the command wrapped in `timeout`, `nice`, `ionice` and `prlimit` in direct mode. Parameters must match the configured regex, use only `A-Za-z0-9@%+=:,./_-` and not start with `-`; the gate checks them again on the server. Only offered when at least one host is configured. Details in [PLAN.md](PLAN.md).

* * *

## Proof

Every finding is recorded with `finding(title, severity, claim, evidence[], reasoning, test?)`.

- `evidence`: one or more `{file, line, quote}`. Augur checks each quote against the file at that line (whitespace-normalized). A finding with a quote that does not match is rejected and the model is told why.
- `reasoning`: why the evidence supports the claim.
- `test`: optional Go test that should fail if the finding is true. Augur does not run it; it is stored in the plan for the implementation stage.

Status ladder:

| Status | Meaning | Set by |
|---|---|---|
| suspected | claim and reasoning, no verified quote | Augur, when evidence is empty |
| evidenced | every quote verified against the code | Augur |
| confirmed | the proposed test fails as predicted | outside Augur: a later stage, another tool, or Vicente |

Augur can only reach evidenced, since it never runs code. Fixes start from evidenced or confirmed findings only.

* * *

## Limits

All configurable in the Nix config (`limits.*`):

| Limit | Default |
|---|---|
| steps per run | 50 |
| output per tool call | 2000 lines or 50 KB |
| time per model call | 120 s |
| time per tool call | 30 s |
| time per `edil` / `vet` call | 300 s |
| tokens per run | 500k |
| time per run | 1800 s (the systemd scope is killed 300 s later) |
| processes per program, children included | 64 |
| memory per program, children included | 2048 MB, no swap |
| CPU per program | 100 % (one core) |
| whole run (systemd scope) | 256 tasks, 4 GB, no swap, 200 % CPU |

Every program runs in its own cgroup v2 inside the run's delegated scope, and everything in it is killed when the program exits or times out. Augur refuses to start without a delegated cgroup unless `sandbox.allow_no_cgroup` is set (process groups only: no resource limits, `setsid` escapes).

When a limit is hit, Augur makes one final call with tools disabled asking the model to finish the plan, then exits with code `2`.

* * *

## Plan file

`~/.local/state/augur/<repo-name>-<short hash of abs path or URL>/plan.md`, outside the repo.

```markdown
# Augur plan: janus

## Learned
- Entry point is cmd/janus/main.go; HTTP handlers live in internal/api.

## Findings
### F1 [high] [evidenced] Refresh token survives logout
- Claim: logout deletes the access token only; the refresh token can mint new ones.
- Evidence:
	- internal/auth/logout.go:41 `store.DeleteAccess(ctx, tokenID)`
	- internal/auth/refresh.go:88 `claims, err := verifyRefresh(token)`
- Reasoning: logout never touches the refresh store, and refresh only verifies the signature.
- Test: TestF1_RefreshAfterLogoutFails (below)

## Questions
- Q1: Should logout revoke every session or only the current one?
	- Answer:

## Access requests
- R1: http_get pkg.go.dev/golang.org/x/oauth2: allowed for run 2026-11-24T18:02
	- Permanent: `http.allow = [ ... "pkg.go.dev" ];`

## Proposed changes
- [ ] P1: Revoke refresh tokens on logout (fixes F1)
```

- Written incrementally, so an interrupted run still leaves a usable plan.
- Questions are answered in the file; the next `scan` reads the answers first.
- A ticked `[x]` box is Vicente's approval for the implementation stage.

* * *

## Audit log

`.../<repo>/runs/<timestamp>.jsonl`: one line per model request, response, tool call and tool result, with token counts.

* * *

## Prompt

OpenCode's Explore agent prompt, copied as is with MIT attribution in the source, plus Augur rules: record findings with `finding` as you go, quote the exact lines as evidence, propose a failing test when possible, ask instead of guessing, request access instead of working around a limit.

* * *

## Not in v1

Compaction, subagents, parallel tool calls, multiple providers in one run, `govulncheck`, running tests or code.

* * *

## Build

- New Go repo `augur`, Nix flake, Edil clean from the first commit; `nix flake check` runs tests and Edil.

### Tests (no API key needed)

- Scope: escapes via `..`, symlinks, denied files, grants for one run only.
- Argv: golden tests for every tool in both trust modes, including hostile inputs (`--output=x` as a path, refs starting with `-`).
- Network checks: allowlist, private IPs, a name resolving to `127.0.0.1`, redirects.
- Proof: matching quote, wrong line, invented quote, empty evidence.
- Agent loop: a fake OpenAI-compatible server (`httptest`) scripting tool calls, limits and the final summary call.

### Milestones

1. Tools, scope and proof checks, fully tested.
2. Agent loop against the fake model.
3. Nix packaging with `mkAugur`.
4. First real run on Janus by Vicente; tune the prompt from the plan and audit log.
