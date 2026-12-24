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
    inherit (inputs) gomod2nix;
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
    let
      jsTested = pkgs.tdl-js.override { withTests = true; };
    in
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
          tdl-gen-mermaid
          protoc-gen-buffa
          ;
        default = pkgs.tdl;
        # The npm tarballs the release publishes.
        npm = pkgs.tdl-npm;
        # The tarballs and SHA256SUMS the release uploads and attests.
        release = pkgs.tdl-release;
        tree-sitter-tdl = pkgs.python3Packages.tree-sitter-tdl;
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

      # Building the JS workspace runs its tests under node, which replay
      # testdata/plugin through the debug port.
      checks.js-sdk-node = jsTested;

      # The same compiled tests under bun test.
      checks.js-sdk-bun = jsTested.overrideAttrs (old: {
        pname = "tdl-js-bun";
        nativeBuildInputs = old.nativeBuildInputs ++ [ pkgs.bun ];
        checkPhase = ''
          runHook preCheck
          HOME=$TMPDIR bun test dist/test
          runHook postCheck
        '';
      });

      # The remark plugin's tests, under node and bun, against the packaged
      # tdl, which carries tdl-gen-mermaid beside it.
      checks.remark-tdl-mermaid = jsTested.overrideAttrs (old: {
        pname = "remark-tdl-mermaid";
        nativeBuildInputs = old.nativeBuildInputs ++ [ pkgs.bun ];
        checkPhase = ''
          runHook preCheck
          export TDL=${pkgs.lib.getExe pkgs.tdl} HOME=$TMPDIR
          node --test 'remark-tdl-mermaid/dist/test/**/*.test.js'
          (cd remark-tdl-mermaid && bun test ./dist/test)
          runHook postCheck
        '';
      });

      # Runs the Go the go backend writes under json and parses what it
      # prints with the schemas the zod backend writes for the same model,
      # so Go writes the wire convention zod reads.
      checks.gen-go-zod =
        let
          zod = pkgs.callPackage ./zod.nix { };
        in
        pkgs.runCommand "tdl-gen-go-zod"
          {
            nativeBuildInputs = [
              pkgs.tdl
              pkgs.go
              pkgs.nodejs
              pkgs.typescript
            ];
          }
          ''
            export HOME=$TMPDIR GOCACHE=$TMPDIR/go-cache GOFLAGS= GOPROXY=off GOTOOLCHAIN=local CGO_ENABLED=0
            mkdir out
            cp ${../testdata/gen/wire/source.tdl} out/source.tdl
            tdl gen out/source.tdl
            cp ${../testdata/gen/wire/main.go} out/go/main.go
            printf 'module example.com/wire\n\ngo 1.21\n' > out/go/go.mod
            (cd out/go && go run .) > values.jsonl
            cd out/zod
            ln -s ${zod}/lib/node_modules node_modules
            echo '{"type": "module"}' > package.json
            tsc --strict --exactOptionalPropertyTypes \
              --module nodenext --moduleResolution nodenext --target es2022 *.zod.ts
            node --input-type=module -e '
              import { readFileSync } from "node:fs";
              const { Lease } = await import("./wire.zod.js");
              for (const line of readFileSync("../../values.jsonl", "utf8").trim().split("\n")) {
                const r = Lease.safeParse(JSON.parse(line));
                if (!r.success) { console.error(line, r.error.message); process.exit(1); }
              }'
            touch $out
          '';

      # Runs tdl-gen-yolo from the package over the smoke model, replaying
      # a recorded conversation, so the plugin starts, answers, and writes
      # what the recording says without a key or the network.
      checks.gen-yolo =
        pkgs.runCommand "tdl-gen-yolo"
          {
            nativeBuildInputs = [ pkgs.tdl ];
            TDL_YOLO_REPLAY = ../testdata/yolo/smoke;
          }
          ''
            { cat ${../testdata/gen/smoke/source.tdl}; echo; cat $TDL_YOLO_REPLAY/target.tdl; } > source.tdl
            tdl gen --target yolo -o out source.tdl
            diff -r --exclude=.tdl-output $TDL_YOLO_REPLAY/want out
            touch $out
          '';

      # Lints the openapi backend's document in each version with vacuum,
      # a second implementation beside the schemas its tests validate
      # against. The rules turned off are ones a document holding schemas
      # and no paths cannot satisfy, and any other warning fails.
      checks.gen-openapi =
        let
          ruleset = pkgs.writeText "vacuum-ruleset.yaml" ''
            extends: [[vacuum:oas, recommended]]
            rules:
              info-description: off
              component-description: off
              oas3-api-servers: off
              oas3-missing-example: off
              oas3-unused-component: off
              oas2-api-host: off
              oas2-api-schemes: off
              oas2-unused-definition: off
          '';
        in
        pkgs.runCommand "tdl-gen-openapi"
          {
            nativeBuildInputs = [
              pkgs.tdl
              pkgs.vacuum-go
            ];
          }
          ''
            for v in 3.1 3.0 2.0; do
              sed "s/out(\"openapi\")/out(\"openapi\") openapi(\"$v\")/" \
                ${../testdata/gen/smoke/source.tdl} > source.tdl
              tdl gen --target openapi -o "out-$v" source.tdl
              vacuum lint --no-banner --no-style --details --fail-severity warn \
                --ruleset ${ruleset} "out-$v"/*.openapi.yaml
            done
            touch $out
          '';

    };
}
