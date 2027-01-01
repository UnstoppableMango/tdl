{
  config,
  inputs,
  version,
  ...
}:
let
  overlay = import ./overlay.nix {
    inherit version;
    inherit (inputs.nixpkgs) lib;
    inherit (inputs) gomod2nix blood;
  };
in
{
  flake = {
    overlays.default = overlay;

    homeModules = {
      default = ./hm-module.nix;
      tdl = ./hm-module.nix;
    };

    homeManagerModules = {
      inherit (config.flake.homeModules) default tdl;
    };

    flakeModules = {
      default = ./flake-module.nix;
      tdl = ./flake-module.nix;
    };
  };

  perSystem =
    { pkgs, system, ... }:
    {
      # overlays.go carries Go point releases nixpkgs has yet to ship, so
      # govulncheck sees a patched standard library.
      _module.args.pkgs = import inputs.nixpkgs {
        inherit system;
        overlays = [
          inputs.mangopkgs.overlays.go
          overlay
        ];
      };

      packages = {
        inherit (pkgs)
          tdl
          tdl-gmk
          tdl-portable
          vscode-tdl
          tdl-dotnet
          tdl-gen-csharp-tool
          tdl-rust
          tdl-js
          tdl-blood
          tdl-gen-mermaid
          protoc-gen-buffa
          bproto
          ;
        default = pkgs.tdl;
        # The npm tarballs the release publishes.
        npm = pkgs.tdl-npm;
        # The tarballs and SHA256SUMS the release uploads and attests.
        release = pkgs.tdl-release;
        tree-sitter-tdl = pkgs.python3Packages.tree-sitter-tdl;
        inherit (pkgs) tree-sitter-tdl-wasm;
        # Every plugin the Go tests run from PATH, for CI's race run: a plugin
        # this repository serves outside `tdl` joins here, not the workflow.
        plugins = pkgs.symlinkJoin {
          name = "tdl-plugins";
          paths = [ pkgs.tdl ];
        };
        # The README's demo GIF; `make demo` copies it into docs/demo.
        demo = pkgs.callPackage ./demo.nix { };
      };

      # `nix flake check` builds checks and not packages, and building the
      # extension is what typechecks and bundles it.
      checks.vscode-tdl = pkgs.vscode-tdl;

      # Building the binding imports it and parses the prelude with it.
      checks.tree-sitter-tdl = pkgs.python3Packages.tree-sitter-tdl;

      # Building the .NET plugins runs their tests: the SDK's replay
      # testdata/plugin, and the C# backend's compile what it generates.
      checks.dotnet-sdk = pkgs.tdl-dotnet.override { withTests = true; };

      # Building the Rust workspace runs its tests, which replay
      # testdata/plugin through the debug port.
      checks.rust-sdk = pkgs.tdl-rust;

      # Building the Blood workspace runs blood test, whose debug port
      # replays testdata/plugin.
      checks.blood-sdk = pkgs.tdl-blood;
    };
}
