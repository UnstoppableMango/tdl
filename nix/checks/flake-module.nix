# Evaluates consumer flakes that import flake-module.nix and builds
# their outputs. tdl-gen is left out: --verify compares against
# generated output on disk, and the fixture has none.
{
  pkgs,
  inputs,
  system,
}:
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
        imports = [ ../flake-module.nix ];
        perSystem = _: {
          _module.args.pkgs = consumerPkgs;
          inherit tdl;
        };
      };
  model = {
    src = ../../testdata/conformance/entity;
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
]
