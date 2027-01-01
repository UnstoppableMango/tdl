{
  lib,
  gomod2nix,
  blood,
  version,
}:
lib.composeManyExtensions [
  gomod2nix.overlays.default
  blood.overlays.default
  (final: prev: {
    tdl = final.callPackage ./cmd.nix {
      inherit version;
      go = final.go_1_27; # TODO: consolidate with flake.nix; optionally go.mod too
    };

    tdl-portable = final.callPackage ./portable.nix {
      inherit version;
      go = final.go_1_27;
    };

    tdl-npm = final.callPackage ./npm.nix { inherit version; };

    tdl-release = final.callPackage ./release.nix {
      inherit version;
      # Its GOOS and GOARCH name the build platform, whose tdl writes the
      # completion scripts.
      go = final.buildPackages.go_1_27;
    };

    tdl-gmk = final.callPackage ./gmk.nix {
      inherit version;
      go = final.go_1_27;
    };

    vscode-tdl = final.callPackage ./vscode-extension.nix { inherit version; };

    tdl-dotnet = final.callPackage ./dotnet.nix { inherit version; };

    tdl-gen-csharp-tool = final.callPackage ./dotnet-tool.nix { inherit version; };

    tdl-rust = final.callPackage ./rust.nix { inherit version; };

    tdl-js = final.callPackage ./js.nix { inherit version; };

    tdl-gen-mermaid = final.callPackage ./mermaid.nix { inherit version; };

    tdl-blood = final.callPackage ./blood.nix { inherit version; };

    protoc-gen-buffa = final.callPackage ./protoc-gen-buffa.nix { };

    bproto = final.callPackage ./bproto.nix { };

    tree-sitter-tdl-wasm = final.callPackage ./tree-sitter-tdl-wasm.nix { };

    pythonPackagesExtensions = prev.pythonPackagesExtensions ++ [
      (pyFinal: _: {
        tree-sitter-tdl = pyFinal.callPackage ./tree-sitter-tdl.nix { };
      })
    ];
  })
]
