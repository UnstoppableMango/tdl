{
  description = "tdl - Type Description Language";

  inputs = {
    nixpkgs.url = "github:nixos/nixpkgs?ref=nixos-unstable";
    systems.url = "github:UnstoppableMango/nix-systems";

    flake-parts = {
      url = "github:hercules-ci/flake-parts";
      inputs.nixpkgs-lib.follows = "nixpkgs";
    };

    treefmt-nix = {
      url = "github:numtide/treefmt-nix";
      inputs.nixpkgs.follows = "nixpkgs";
    };

    gomod2nix = {
      url = "github:nix-community/gomod2nix";
      inputs.nixpkgs.follows = "nixpkgs";
      inputs.flake-utils.inputs.systems.follows = "systems";
    };

    mangonix = {
      url = "github:UnstoppableMango/nix";
      inputs.nixpkgs.follows = "nixpkgs";
      inputs.systems.follows = "systems";
      inputs.flake-parts.follows = "flake-parts";
      inputs.treefmt-nix.follows = "treefmt-nix";
      inputs.gomod2nix.follows = "gomod2nix";
    };

    # graphify and gremlins for the devShell
    mangopkgs = {
      url = "github:unmango/pkgs";
      inputs.nixpkgs.follows = "nixpkgs";
      inputs.systems.follows = "systems";
      inputs.flake-parts.follows = "flake-parts";
      inputs.treefmt-nix.follows = "treefmt-nix";
    };

    # Only checks.hm-module evaluates this; the module itself takes no input.
    home-manager = {
      url = "github:nix-community/home-manager";
      inputs.nixpkgs.follows = "nixpkgs";
    };
  };

  outputs =
    inputs@{ flake-parts, ... }:
    flake-parts.lib.mkFlake { inherit inputs; } {
      systems = import inputs.systems;

      imports = with inputs; [
        systems.flakeModule or { }
        treefmt-nix.flakeModule
        mangonix.flakeModules.ci
        ./nix
        ./nix/gate.nix
        ./nix/hercules.nix
      ];

      _module.args.version = "0.6.2"; # x-release-please-version

      perSystem =
        {
          config,
          inputs',
          pkgs,
          ...
        }:
        let
          # graphify reading TDL through the grammar's Python binding, built
          # against graphify's own interpreter.
          graphify = inputs'.mangopkgs.packages.graphify.withGrammars (ps: [
            (ps.callPackage ./nix/tree-sitter-tdl.nix { })
          ]);
        in
        {
          checks.graphify = pkgs.callPackage ./nix/checks/graphify.nix { inherit graphify; };

          # What `make tidy dotnet-deps generate textmate` runs, the Renovate
          # fixup's first step (nix/hercules.nix), so it builds no other tool.
          devShells.fixup = pkgs.mkShell {
            packages = with pkgs; [
              # 10 builds dotnet/; 8 builds the C# backend's generated code,
              # whose floor is net8.0.
              (dotnetCorePackages.combinePackages [
                dotnetCorePackages.sdk_10_0
                dotnetCorePackages.sdk_8_0
              ])
              go_1_27 # TODO: consolidate with nix/overlay.nix
              gomod2nix
              gnumake
              nodejs
              buf
              protobuf # protoc, for buf's C# generator
              protoc-gen-go
              protoc-gen-buffa # for rust/, from nix/protoc-gen-buffa.nix
            ];
          };

          devShells.default = pkgs.mkShell {
            inputsFrom = [ config.devShells.fixup ];
            packages = with pkgs; [
              direnv
              gopls
              golangci-lint
              govulncheck
              ghc
              nixfmt
              markdownlint-cli2
              bun # js/'s tests run under bun test as well as node --test
              cargo
              rustc
              clippy
              rustfmt
              smithy-cli
              # The tools the tests run without -short beside these, as
              # checks.go-test has them (nix/gate.nix): tsc 7.1 for the content
              # mapper, likec4, cml-check, and tdl-gen-csharp and
              # tdl-gen-mermaid from the tdl package.
              tdl
              (callPackage ./nix/tsc.nix { })
              inputs'.mangopkgs.packages.likec4
              (callPackage ./nix/cml-check.nix {
                inherit (inputs'.mangopkgs.packages) context-mapper-cli;
              })
              tree-sitter
              deepsource
              zip
              biome
              graphify
              inputs'.mangopkgs.packages.gremlins
            ];
            # The zod backend's tests type check and run its output with the
            # zod package, and the typescript importer reads with TypeScript
            # 5's compiler API, which TypeScript 7's native tsc lacks; both
            # are found here.
            NODE_PATH = pkgs.lib.makeSearchPath "lib/node_modules" [
              (pkgs.callPackage ./nix/zod.nix { })
              pkgs.typescript_5
            ];
          };

          devShells.treesitter = pkgs.mkShell {
            packages = [
              pkgs.go_1_27
              pkgs.gnumake
              pkgs.nodejs
              pkgs.tree-sitter
            ];
          };

          devShells.govulncheck = pkgs.mkShell {
            packages = [
              pkgs.go_1_27
              pkgs.govulncheck
            ];
          };

          # What `make vscode-test` needs: the extension's toolchain, go to
          # build the server, and an editor under a virtual display.
          # VSCodium rather than a build @vscode/test-electron downloads, which
          # is linked against a loader NixOS does not have, and rather than
          # VS Code, which is unfree. VS_CODE names the Electron binary and
          # not bin/codium: that is the command-line launcher, which starts
          # the editor in the background and exits 0 before a test has run.
          devShells.vscode = pkgs.mkShell {
            packages = [
              pkgs.go_1_27
              pkgs.gnumake
              pkgs.nodejs
              pkgs.xvfb-run
            ];
            VS_CODE = "${pkgs.vscodium}/lib/vscode/codium";
          };

          treefmt = {
            programs = {
              actionlint.enable = true;
              biome = {
                enable = true;
                includes = [
                  "editors/vscode/**/*.ts"
                  "js/**/*.ts"
                  "npm/**/*.js"
                ];
                settings = removeAttrs (builtins.fromJSON (builtins.readFile ./editors/vscode/biome.json)) [
                  "$schema"
                  "files"
                ];
              };
              buf.enable = true;
              gofmt.enable = true;
              jsonfmt.enable = true;
              mdformat = {
                enable = true;
                settings.wrap = "keep";
              };
              nixfmt.enable = true;
              rustfmt.enable = true;
              taplo.enable = true;
              yamlfmt = {
                enable = true;
                settings.formatter.retain_line_breaks_single = true;
              };
              zizmor.enable = true;
            };

            settings.formatter.jsonfmt.options = [
              "--indent"
              "\t"
            ];

            settings.global.excludes = [
              ".claude/**"
              "*.golden"
              "CHANGELOG.md"
              "nix/gomod2nix.toml"
              "rust/Cargo.lock"
              "rust/tdl-plugin/src/generated/*"
              "js/tdl-plugin/src/generated/**"
              "flake.lock"
              "*.tdl"
              ".github/skills/**/SKILL.md"
              "skills/**/SKILL.md"
              "skills/*/references/**"
              "tree-sitter/src/*.json"
              "editors/vscode/syntaxes/*.json"
              "testdata/mermaid/**/want/**"
            ];
          };
        };
    };
}
