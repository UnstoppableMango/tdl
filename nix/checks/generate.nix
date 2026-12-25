# make generate leaves no diff: buf regenerates every language's
# types from proto/ with the devShell's plugins, offline, and the
# result must be what is committed.
{ pkgs }:
let
  # protoc-gen-es, as js/'s lock pins it.
  jsModules = pkgs.importNpmLock.buildNodeModules {
    npmRoot = ../../js;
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
      root = ../../.;
      fileset = pkgs.lib.fileset.unions [
        ../../buf.yaml
        ../../buf.gen.yaml
        ../../proto
        ../../ir/ir.pb.go
        ../../plugin/plugin.pb.go
        ../../dotnet/Tdl.Plugin/Generated
        ../../rust/tdl-plugin/src/generated
        ../../js/tdl-plugin/src/generated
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
  ''
