{
	description = "Augur: a read-only scout for Go repos";

	inputs = {
		nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";
		edil.url = "github:quierounnombre/go-Edil";
		edil.inputs.nixpkgs.follows = "nixpkgs";
	};

	outputs = { self, nixpkgs, edil }:
	let
		system = "x86_64-linux";
		pkgs = nixpkgs.legacyPackages.${system};
		edilBin = edil.packages.${system}.default;

		augur = pkgs.buildGoModule {
			pname = "augur";
			version = "0.1.0";
			src = ./.;
			subPackages = [ "cmd/augur" "cmd/augur-gate" ];
			# Standard library only: nothing to vendor.
			vendorHash = null;
			# Pure Go: Landlock must restrict every thread, which Go can only
			# do (AllThreadsSyscall) without cgo.
			env.CGO_ENABLED = 0;
			# The tests need git, rg and friends; they run in checks.test.
			doCheck = false;
		};

		# The only programs Augur can find. Versions are pinned by flake.lock.
		runtime = [ pkgs.git pkgs.ripgrep pkgs.tree pkgs.curl pkgs.iputils pkgs.go pkgs.coreutils pkgs.openssh edilBin ];

		# mkAugur bakes a config into a wrapped binary: changing the config
		# means rebuilding. The API key never goes here (the store is
		# world-readable); use augur init, AUGUR_API_KEY or AUGUR_API_KEY_FILE.
		#
		# The binary is started in its own systemd user scope, so the whole run
		# (Augur and everything it starts) shares the scope limits, and the
		# scope is killed after run_timeout_s plus a margin whatever happens
		# inside. Delegate=yes lets Augur give each program a smaller cgroup of
		# its own (limits.procs, limits.memory_mb, limits.cpu_percent); without
		# one it refuses to start unless sandbox.allow_no_cgroup is set.
		mkAugur = { config ? {}, scope ? {}, systemdRun ? "${pkgs.systemd}/bin/systemd-run" }:
		let
			limits = {
				tasks = 256;
				memory = "4G";
				cpu = "200%";
				# Lower than the desktop's default 100: under load, you win.
				cpuWeight = 20;
				ioWeight = 20;
			} // scope;
			runTimeout = (config.limits or {}).run_timeout_s or 1800;
			wrapped = pkgs.symlinkJoin {
				name = "augur-wrapped";
				paths = [ augur ];
				nativeBuildInputs = [ pkgs.makeWrapper ];
				postBuild = ''
					wrapProgram $out/bin/augur \
						--set AUGUR_CONFIG ${pkgs.writeText "augur-config.json" (builtins.toJSON config)} \
						--set PATH ${pkgs.lib.makeBinPath runtime}
				'';
			};
		in pkgs.writeShellScriptBin "augur" ''
			# An MCP server lives as long as its client: no run time limit.
			max=${toString (runTimeout + 300)}
			if [ "''${1-}" = mcp ]; then max=infinity; fi
			exec ${systemdRun} --user --scope --quiet --collect \
				-p Delegate=yes \
				-p TasksMax=${toString limits.tasks} \
				-p MemoryMax=${limits.memory} \
				-p MemorySwapMax=0 \
				-p CPUQuota=${limits.cpu} \
				-p CPUWeight=${toString limits.cpuWeight} \
				-p IOWeight=${toString limits.ioWeight} \
				-p RuntimeMaxSec="$max" \
				-- ${wrapped}/bin/augur "$@"
		'';

		# mkGate is the server side of an ssh host with gate = true: augur-gate
		# with its own config baked in. Pass it the same commands attrset as the
		# client so the two never drift. On the server, for a dedicated user
		# with a real shell (sshd runs the forced command through it) and never
		# root (the gate refuses root):
		#
		#   users.users.augur = { isNormalUser = true; openssh.authorizedKeys.keys = [
		#     ''command="${gate}/bin/augur-gate",restrict ssh-ed25519 AAAA... augur''
		#   ]; };
		# path: sshd gives a forced command a minimal PATH, which on NixOS has
		# almost nothing in it, so commands are looked up in the system profile.
		mkGate = { commands, limits ? {}, path ? "/run/current-system/sw/bin" }: pkgs.symlinkJoin {
			name = "augur-gate";
			paths = [ augur ];
			nativeBuildInputs = [ pkgs.makeWrapper ];
			postBuild = ''
				rm $out/bin/augur
				wrapProgram $out/bin/augur-gate \
					--set AUGUR_GATE_CONFIG ${pkgs.writeText "augur-gate.json" (builtins.toJSON { inherit commands limits path; })}
			'';
		};

		goCheck = name: script: pkgs.runCommand name { nativeBuildInputs = runtime ++ [ pkgs.procps pkgs.util-linux pkgs.gnugrep ]; } ''
			cp -r ${./.} src
			chmod -R u+w src
			cd src
			export HOME=$TMPDIR GOTOOLCHAIN=local GOFLAGS=-mod=mod GOPROXY=off CGO_ENABLED=0 EDIL=${edilBin}/bin/edil
			${script}
			touch $out
		'';
	in {
		lib = { inherit mkAugur mkGate; };

		packages.${system} = {
			default = mkAugur {};
			unwrapped = augur;
		};

		devShells.${system}.default = pkgs.mkShell {
			packages = runtime;
			# Landlock needs a pure Go build; with cgo, augur refuses to start.
			CGO_ENABLED = 0;
		};

		checks.${system} = {
			test = goCheck "test" "go test ./...";
			lint = goCheck "lint" "go vet -vettool=${edilBin}/bin/edil ./...";
		};
	};
}
