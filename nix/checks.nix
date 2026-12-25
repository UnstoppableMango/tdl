{ config, inputs, ... }:
{
  perSystem =
    {
      pkgs,
      lib,
      system,
      graphify,
      ...
    }:
    let
      callCheck = lib.callPackageWith (pkgs // checkArgs);
      checkArgs = {
        inherit inputs system graphify;
        overlay = config.flake.overlays.default;
        jsTested = pkgs.tdl-js.override { withTests = true; };
        go = pkgs.go_1_27;
        dotnet-sdk = pkgs.dotnetCorePackages.sdk_10_0;
        tsc = pkgs.callPackage ./tsc.nix { };
        zod = pkgs.callPackage ./zod.nix { };
        smokeCheck = callCheck ./checks/lib/smoke.nix { };
        debugCheck = callCheck ./checks/lib/debug.nix { };
      };
      files = lib.filterAttrs (file: type: type == "regular" && lib.hasSuffix ".nix" file) (
        builtins.readDir ./checks
      );
    in
    {
      checks = lib.mapAttrs' (
        file: _: lib.nameValuePair (lib.removeSuffix ".nix" file) (callCheck ./checks/${file} { })
      ) files;
    };
}
