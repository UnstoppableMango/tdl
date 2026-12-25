# The same compiled tests under bun test.
{ pkgs, jsTested }:
jsTested.overrideAttrs (old: {
  pname = "tdl-js-bun";
  nativeBuildInputs = old.nativeBuildInputs ++ [ pkgs.bun ];
  checkPhase = ''
    runHook preCheck
    HOME=$TMPDIR bun test dist/test
    runHook postCheck
  '';
})
