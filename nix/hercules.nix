# The nightly job builds `demo` and the devShells, which bring vhs, chromium,
# ffmpeg, and vscodium into a lock update's fetch and can fail on Hydra without
# anything in this repository changing.
#
# A fresh checkout gives every file one mtime, so a file target needs `-B`.
# The fixup shell holds only what the first step runs, so no run builds the
# default shell's tools, cml-check's download from Maven Central among them.
# tree-sitter's output is only stable against the treesitter shell's CLI.
{
  ci.nightly.packages = [ "demo" ];

  perSystem.ci.fixup.steps = [
    "nix develop .#fixup --command make -B tidy dotnet-deps generate textmate"
    "nix develop .#treesitter --command make -B treesitter"
  ];
}
