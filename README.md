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
})
```

The config is baked into the binary: change it, rebuild. Every unset field has a default (see `internal/config/defines.go`). The tools Augur runs (`git`, `rg`, `tree`, `curl`, `ping`, `go`, `edil`) come from the same flake.

## Use

```
augur init                                   # store the API key (hidden prompt, or piped on stdin)
augur scan ~/code/janus                      # map the project, look for probable bugs
augur scan ~/code/janus --task "token revocation" --context notes.md
augur scan https://github.com/owner/repo     # cloned shallow into ~/.cache/augur/repos
```

Output:

```
plan:  ~/.local/state/augur/janus-1a2b3c4d/plan.md
audit: ~/.local/state/augur/janus-1a2b3c4d/runs/20261125T081500Z.jsonl
steps: 23, tokens: 184213, ended: done
```

Exit codes: `0` done, `1` error, `2` a limit ended the run (the plan is still written).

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
