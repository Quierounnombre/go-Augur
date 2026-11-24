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
			subPackages = [ "cmd/augur" ];
			# Standard library only: nothing to vendor.
			vendorHash = null;
			# The tests need git, rg and friends; they run in checks.test.
			doCheck = false;
		};

		# The only programs Augur can find. Versions are pinned by flake.lock.
		runtime = [ pkgs.git pkgs.ripgrep pkgs.tree pkgs.curl pkgs.iputils pkgs.go pkgs.coreutils edilBin ];

		# mkAugur bakes a config into a wrapped binary: changing the config
		# means rebuilding. The API key never goes here (the store is
		# world-readable); use augur init, AUGUR_API_KEY or AUGUR_API_KEY_FILE.
		mkAugur = { config ? {} }: pkgs.symlinkJoin {
			name = "augur";
			paths = [ augur ];
			nativeBuildInputs = [ pkgs.makeWrapper ];
			postBuild = ''
				wrapProgram $out/bin/augur \
					--set AUGUR_CONFIG ${pkgs.writeText "augur-config.json" (builtins.toJSON config)} \
					--set PATH ${pkgs.lib.makeBinPath runtime}
			'';
		};

		goCheck = name: script: pkgs.runCommand name { nativeBuildInputs = runtime ++ [ pkgs.procps ]; } ''
			cp -r ${./.} src
			chmod -R u+w src
			cd src
			export HOME=$TMPDIR GOTOOLCHAIN=local GOFLAGS=-mod=mod GOPROXY=off EDIL=${edilBin}/bin/edil
			${script}
			touch $out
		'';
	in {
		lib.mkAugur = mkAugur;

		packages.${system} = {
			default = mkAugur {};
			unwrapped = augur;
		};

		devShells.${system}.default = pkgs.mkShell {
			packages = runtime;
		};

		checks.${system} = {
			test = goCheck "test" "go test ./...";
			lint = goCheck "lint" "go vet -vettool=${edilBin}/bin/edil ./...";
		};
	};
}
