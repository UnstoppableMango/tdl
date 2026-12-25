# Evaluates the nix backend's file against nixpkgs' lib, through values
# lib.evalModules must accept and refuse.
{
  smokeCheck,
  path,
  nix,
  nixfmt,
}:
smokeCheck "nix" [ nix nixfmt ] ''
  export NIX_STATE_DIR=$TMPDIR/state NIX_STORE_DIR=$TMPDIR/store NIX_LOG_DIR=$TMPDIR/log
  nixfmt --check out/smoke.nix
  nix-instantiate --eval --strict ${../../testdata/nix/smoke.nix} \
    --arg lib 'import ${path}/lib' --arg file "$PWD/out/smoke.nix"
''
