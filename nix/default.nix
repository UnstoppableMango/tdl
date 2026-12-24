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

      checks.hm-module =
        let
          pkgs = import inputs.nixpkgs {
            inherit system;
            overlays = [ overlay ];
            config.allowUnfree = true;
          };
        in
        pkgs.callPackage ./checks/hm-module.nix {
          inherit (inputs.home-manager.lib) homeManagerConfiguration;
        };

      # The release binaries: static, cross-compiled, and runnable here.
      checks.tdl-portable = pkgs.callPackage ./checks/portable.nix { go = pkgs.go_1_27; };

      # The npm packages install offline and run tdl through the shim.
      checks.npm-tdl = pkgs.callPackage ./checks/npm.nix {
        go = pkgs.go_1_27;
        tsc = pkgs.callPackage ./tsc.nix { };
      };
      # Each tarball holds the same files, and the native one runs.
      checks.tdl-release = pkgs.callPackage ./checks/release.nix { go = pkgs.go_1_27; };

      # Building the binding imports it and parses the prelude with it.
      checks.tree-sitter-tdl = pkgs.python3Packages.tree-sitter-tdl;

      # The WebAssembly parser under web-tree-sitter, over the same corpus
      # and highlights query as tree-sitter/corpus.sh.
      checks.tree-sitter-tdl-wasm =
        let
          # It has no dependencies, so the registry's tarball is the whole
          # package.
          webTreeSitter = pkgs.fetchurl {
            url = "https://registry.npmjs.org/web-tree-sitter/-/web-tree-sitter-0.27.1.tgz";
            hash = "sha512-qtx0VyUyNRHtL3ze7+v0hCKB/sLcAmY7ZAVp/ZK/bCj0yED8ptvNrr7Vd7DwDyKDWN9baqcUx4uaD2r2ql+6IA==";
          };
          src = pkgs.lib.fileset.toSource {
            root = ../.;
            fileset = pkgs.lib.fileset.unions [
              ../tree-sitter/corpus.mjs
              ../tree-sitter/queries
              ../testdata/conformance
              ../testdata/invalid
            ];
          };
        in
        pkgs.runCommand "tdl-tree-sitter-wasm" { nativeBuildInputs = [ pkgs.nodejs ]; } ''
          cp -r ${src} work
          chmod -R u+w work
          mkdir -p work/node_modules/web-tree-sitter
          tar -xzf ${webTreeSitter} -C work/node_modules/web-tree-sitter --strip-components=1
          node work/tree-sitter/corpus.mjs ${pkgs.tree-sitter-tdl-wasm}/tree-sitter-tdl.wasm
          touch $out
        '';

      # Building the .NET plugins runs their tests: the SDK's replay
      # testdata/plugin, and the C# backend's compile what it generates.
      checks.dotnet-sdk = pkgs.tdl-dotnet.override { withTests = true; };

      # Installs the .NET tool offline and holds what it writes for the smoke
      # model to what the AOT plugin writes.
      checks.dotnet-tool = pkgs.callPackage ./checks/dotnet-tool.nix {
        dotnet-sdk = pkgs.dotnetCorePackages.sdk_10_0;
      };

      # Runs the .NET debug port from PATH through tdl gen, and holds it to
      # the file the Go debug backend writes for the same model.
      checks.gen-dotnet-debug =
        pkgs.runCommand "tdl-gen-dotnet-debug"
          {
            nativeBuildInputs = [
              pkgs.tdl
              pkgs.tdl-dotnet
            ];
          }
          ''
            export HOME=$TMPDIR DOTNET_CLI_TELEMETRY_OPTOUT=1
            cp ${../testdata/plugin/catalog.tdl} go.tdl
            sed 's/^target debug /target dotnet_debug /' go.tdl > dotnet.tdl
            tdl gen -o go go.tdl
            tdl gen -o dotnet dotnet.tdl
            sed -i 's/^target dotnet_debug$/target debug/' dotnet/model.txt
            diff go/model.txt dotnet/model.txt
            touch $out
          '';

      # Building the Rust workspace runs its tests, which replay
      # testdata/plugin through the debug port.
      checks.rust-sdk = pkgs.tdl-rust;

      # Runs the Rust debug port from PATH through tdl gen, and holds it to
      # the file the Go debug backend writes for the same model.
      checks.gen-rust-debug =
        pkgs.runCommand "tdl-gen-rust-debug"
          {
            nativeBuildInputs = [
              pkgs.tdl
              pkgs.tdl-rust
            ];
          }
          ''
            cp ${../testdata/plugin/catalog.tdl} go.tdl
            sed 's/^target debug /target rust_debug /' go.tdl > rust.tdl
            tdl gen -o go go.tdl 2> go.err
            tdl gen -o rust rust.tdl 2> rust.err
            sed -i 's/^target rust_debug$/target debug/' rust/model.txt
            diff go/model.txt rust/model.txt
            # The warnings too, on stderr, with the file and target names
            # swapped back.
            sed -i 's/^rust\.tdl:/go.tdl:/; s/rust_debug does not/debug does not/' rust.err
            diff go.err rust.err
            touch $out
          '';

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

      # Runs the JS debug port from PATH through tdl gen, and holds it to
      # the file and the warnings the Go debug backend writes for the same
      # model.
      checks.gen-js-debug =
        pkgs.runCommand "tdl-gen-js-debug"
          {
            nativeBuildInputs = [
              pkgs.tdl
              pkgs.tdl-js
            ];
          }
          ''
            cp ${../testdata/plugin/catalog.tdl} go.tdl
            sed 's/^target debug /target js_debug /' go.tdl > js.tdl
            tdl gen -o go go.tdl 2> go.err
            tdl gen -o js js.tdl 2> js.err
            sed -i 's/^target js_debug$/target debug/' js/model.txt
            diff go/model.txt js/model.txt
            sed -i 's/^js\.tdl:/go.tdl:/; s/js_debug does not/debug does not/' js.err
            diff go.err js.err
            touch $out
          '';

      # tdl-gen-mermaid: the executable pkgs.tdl ships, and the portable one
      # for this system, each through tdl gen over the smoke model.
      checks.tdl-gen-mermaid = pkgs.callPackage ./checks/mermaid.nix { go = pkgs.go_1_27; };

      # make generate leaves no diff: buf regenerates every language's
      # types from proto/ with the devShell's plugins, offline, and the
      # result must be what is committed.
      checks.generate =
        let
          # protoc-gen-es, as js/'s lock pins it.
          jsModules = pkgs.importNpmLock.buildNodeModules {
            npmRoot = ../js;
            inherit (pkgs) nodejs;
          };
        in
        pkgs.runCommand "tdl-generate"
          {
            nativeBuildInputs = [
              pkgs.buf
              pkgs.nodejs
              pkgs.protobuf
              pkgs.protoc-gen-go
              pkgs.protoc-gen-buffa
            ];
            src = pkgs.lib.fileset.toSource {
              root = ../.;
              fileset = pkgs.lib.fileset.unions [
                ../buf.yaml
                ../buf.gen.yaml
                ../proto
                ../ir/ir.pb.go
                ../plugin/plugin.pb.go
                ../dotnet/Tdl.Plugin/Generated
                ../rust/tdl-plugin/src/generated
                ../js/tdl-plugin/src/generated
              ];
            };
          }
          ''
            export HOME=$TMPDIR
            cp -r $src committed
            cp -r $src work
            chmod -R u+w work
            cd work
            ln -s ${jsModules}/node_modules js/node_modules
            buf generate
            rm js/node_modules
            diff -r ../committed .
            touch $out
          '';

      # make apex leaves no diff: ANTLR regenerates the Apex parser from
      # the grammar beside it, and the result must be what is committed.
      checks.generate-apex =
        pkgs.runCommand "tdl-generate-apex"
          {
            nativeBuildInputs = [
              pkgs.antlr4
              pkgs.gnumake
              pkgs.go_1_27 # ANTLR formats its Go output with gofmt
            ];
            src = pkgs.lib.fileset.toSource {
              root = ../backend/salesforce/internal/apex;
              fileset = pkgs.lib.fileset.unions [
                ../backend/salesforce/internal/apex/Makefile
                ../backend/salesforce/internal/apex/grammar
                ../backend/salesforce/internal/apex/apex_lexer.go
                ../backend/salesforce/internal/apex/apex_parser.go
              ];
            };
          }
          ''
            cp -r $src work
            chmod -R u+w work
            make -B -C work
            diff -r $src work
            touch $out
          '';

      # Builds bat's cache with the TDL syntax, which refuses a context
      # that does not resolve, and highlights the corpus with it, which
      # compiles every regex.
      checks.bat-tdl =
        pkgs.runCommand "tdl-bat"
          {
            nativeBuildInputs = [ pkgs.bat ];
          }
          ''
            export BAT_CONFIG_DIR=$TMPDIR/config BAT_CACHE_PATH=$TMPDIR/cache
            mkdir -p $BAT_CONFIG_DIR/syntaxes
            cp ${pkgs.tdl}/share/bat/syntaxes/tdl.sublime-syntax $BAT_CONFIG_DIR/syntaxes
            bat cache --build
            bat --list-languages | grep -qx 'TDL:tdl'
            for file in ${../testdata/conformance}/*/source.tdl; do
              bat --color=always --paging=never "$file" > /dev/null
            done
            bat --color=always --paging=never ${../testdata/conformance/constraints/source.tdl} | grep -q $'\e\['
            touch $out
          '';

      # Validates the smithy backend's output with the Smithy CLI, since no Go
      # library can.
      checks.gen-smithy =
        pkgs.runCommand "tdl-gen-smithy"
          {
            nativeBuildInputs = [
              pkgs.tdl
              pkgs.smithy-cli
            ];
          }
          ''
            export HOME=$TMPDIR
            cp ${../testdata/gen/smoke/source.tdl} source.tdl
            tdl gen --target smithy -o out source.tdl
            smithy validate --quiet --no-config out/*.smithy
            touch $out
          '';

      # Type checks the typescript backend's output with tsc --strict.
      checks.gen-typescript =
        pkgs.runCommand "tdl-gen-typescript"
          {
            nativeBuildInputs = [
              pkgs.tdl
              pkgs.typescript
            ];
          }
          ''
            cp ${../testdata/gen/smoke/source.tdl} source.tdl
            tdl gen --target typescript -o out source.tdl
            tsc --noEmit --strict out/*.ts
            touch $out
          '';

      # Type checks the zod backend's module against the oldest zod it
      # supports, and loads it under node, which fails if a schema reads a
      # const before it is initialized.
      checks.gen-zod =
        let
          zod = pkgs.callPackage ./zod.nix { };
        in
        pkgs.runCommand "tdl-gen-zod"
          {
            nativeBuildInputs = [
              pkgs.tdl
              pkgs.nodejs
              pkgs.typescript
            ];
          }
          ''
            cp ${../testdata/gen/smoke/source.tdl} source.tdl
            tdl gen --target zod -o out source.tdl
            cd out
            ln -s ${zod}/lib/node_modules node_modules
            echo '{"type": "module"}' > package.json
            tsc --strict --exactOptionalPropertyTypes \
              --module nodenext --moduleResolution nodenext --target es2022 *.zod.ts
            node --input-type=module \
              -e 'const m = await import("./smoke.zod.js"); m.Payment.parse({ kind: "Cash" });'
            touch $out
          '';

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

      # Builds the csharp plugin's files with every warning an error and the
      # SDK's analyzers, which the plugin's own tests do not run. The project
      # references nothing but the framework, so it restores nothing from
      # NuGet.
      checks.gen-csharp =
        pkgs.runCommand "tdl-gen-csharp"
          {
            nativeBuildInputs = [
              pkgs.tdl
              pkgs.dotnetCorePackages.sdk_10_0
            ];
          }
          ''
            export HOME=$TMPDIR DOTNET_CLI_TELEMETRY_OPTOUT=1 DOTNET_NOLOGO=1 DOTNET_SKIP_FIRST_TIME_EXPERIENCE=1
            cp ${../testdata/gen/smoke/source.tdl} source.tdl
            tdl gen --target csharp -o out source.tdl
            cp ${../testdata/csharp/check.csproj} out/check.csproj
            dotnet build out/check.csproj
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

      # Type checks the haskell backend's module with every warning an error.
      checks.gen-haskell =
        pkgs.runCommand "tdl-gen-haskell"
          {
            nativeBuildInputs = [
              pkgs.tdl
              pkgs.ghc
            ];
          }
          ''
            cp ${../testdata/gen/smoke/source.tdl} source.tdl
            tdl gen --target haskell -o out source.tdl
            ghc -fno-code -Wall -Werror out/*.hs
            touch $out
          '';

      # Evaluates the nix backend's file against nixpkgs' lib, through
      # values lib.evalModules must accept and refuse.
      checks.gen-nix =
        pkgs.runCommand "tdl-gen-nix"
          {
            nativeBuildInputs = [
              pkgs.tdl
              pkgs.nix
              pkgs.nixfmt
            ];
          }
          ''
            export HOME=$TMPDIR NIX_STATE_DIR=$TMPDIR/state NIX_STORE_DIR=$TMPDIR/store NIX_LOG_DIR=$TMPDIR/log
            cp ${../testdata/gen/smoke/source.tdl} source.tdl
            tdl gen --target nix -o out source.tdl
            nixfmt --check out/smoke.nix
            nix-instantiate --eval --strict ${../testdata/nix/smoke.nix} \
              --arg lib 'import ${pkgs.path}/lib' --arg file "$PWD/out/smoke.nix"
            touch $out
          '';

      # Checks the jsonschema backend's document against its metaschema,
      # with a second implementation beside the one its tests use.
      checks.gen-jsonschema =
        pkgs.runCommand "tdl-gen-jsonschema"
          {
            nativeBuildInputs = [
              pkgs.tdl
              pkgs.check-jsonschema
            ];
          }
          ''
            cp ${../testdata/gen/smoke/source.tdl} source.tdl
            tdl gen --target jsonschema -o out source.tdl
            check-jsonschema --check-metaschema out/*.schema.json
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

      # Checks the salesforce backend's metadata XML is well formed. Nothing
      # checks the Apex, which has no parser outside an org.
      checks.gen-salesforce =
        pkgs.runCommand "tdl-gen-salesforce"
          {
            nativeBuildInputs = [
              pkgs.tdl
              pkgs.findutils
              pkgs.libxml2
            ];
          }
          ''
            cp ${../testdata/gen/smoke/source.tdl} source.tdl
            tdl gen --target salesforce -o out source.tdl
            find out -name '*.xml' -exec xmllint --noout {} +
            touch $out
          '';

      # Loads the make functions into GNU make and lists a model with them,
      # from a subdirectory so paths are relative to the loading makefile.
      checks.gmk =
        pkgs.runCommand "tdl-gmk"
          {
            nativeBuildInputs = [ pkgs.gnumake ];
          }
          ''
            mkdir -p project/model/sub project/shim
            cd project
            printf 'package shop\nimport "../shim/type.tdl" as _\n' > model/order.tdl
            echo 'package shop' > model/sub/money.tdl
            echo 'package shim' > shim/type.tdl
            printf 'load ${pkgs.tdl-gmk}/lib/tdl.so\nfiles := $(tdl-files model)\nimports := $(tdl-imports model/order.tdl)\nall: ; @echo "$(files)|$(imports)"\n' > Makefile
            got=$(cd model && make -s -f ../Makefile)
            want='model/order.tdl model/sub/money.tdl|model/order.tdl shim/type.tdl'
            if [ "$got" != "$want" ]; then
              echo "got:  $got" >&2
              echo "want: $want" >&2
              exit 1
            fi
            touch $out
          '';

      # Evaluates consumer flakes that import flake-module.nix and builds
      # their outputs. tdl-gen is left out: --verify compares against
      # generated output on disk, and the fixture has none.
      checks.flake-module =
        let
          consumer = consumerWith pkgs; # already carries the overlay
          consumerWith =
            consumerPkgs: tdl:
            inputs.flake-parts.lib.mkFlake
              {
                inputs = {
                  inherit (inputs) nixpkgs flake-parts;
                  self = { };
                };
              }
              {
                systems = [ system ];
                imports = [ ./flake-module.nix ];
                perSystem = _: {
                  _module.args.pkgs = consumerPkgs;
                  inherit tdl;
                };
              };
          model = {
            src = ../testdata/conformance/entity;
            files = [ "source.tdl" ];
          };
          # Setting src is enough to enable the module, and defines only the
          # checks: the shell is opt-in.
          implied = consumer model;
          shelled = consumer (model // { devShell.enable = true; });
          # A consumer taking package from the flake rather than applying the
          # overlay has no pkgs.tdl-gmk, and still evaluates.
          bare = consumerWith (import inputs.nixpkgs { inherit system; }) (model // { package = pkgs.tdl; });
          # post.packages reach the generation check's PATH and the shell.
          posted = consumer (
            model
            // {
              gen.files = [ "source.tdl" ];
              post.packages = [ pkgs.hello ];
              devShell.enable = true;
            }
          );
          onPath = drv: builtins.elem pkgs.hello (drv.nativeBuildInputs or [ ] ++ drv.buildInputs or [ ]);
          defines = flake: builtins.attrNames (flake.checks.${system} // flake.devShells.${system});
        in
        # enable = false turns everything off, and a consumer setting nothing
        # gets nothing.
        assert defines (consumer (model // { enable = false; })) == [ ];
        assert defines (consumer { }) == [ ];
        assert
          defines implied == [
            "tdl-check"
            "tdl-fmt"
          ];
        assert
          defines bare == [
            "tdl-check"
            "tdl-fmt"
          ];
        assert
          defines shelled == [
            "tdl"
            "tdl-check"
            "tdl-fmt"
          ];
        assert onPath posted.checks.${system}.tdl-gen;
        assert onPath posted.devShells.${system}.tdl;
        pkgs.linkFarmFromDrvs "tdl-flake-module" [
          implied.checks.${system}.tdl-check
          implied.checks.${system}.tdl-fmt
          bare.checks.${system}.tdl-check
          shelled.devShells.${system}.tdl
          # A shell pulling devShells.tdl in with inputsFrom still gets TDL_GMK.
          (pkgs.runCommand "tdl-flake-module-inputs-from" { } ''
            ${(pkgs.mkShellNoCC { inputsFrom = [ shelled.devShells.${system}.tdl ]; }).shellHook}
            test -f "$TDL_GMK"
            touch $out
          '')
        ];
    };
}
