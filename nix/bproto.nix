{
  blood,
  fetchFromGitHub,
  stdenvNoCC,
}:
# Blood's protobuf generator, which Blood's release leaves out, built from
# the tag of the compiler that builds it.
stdenvNoCC.mkDerivation {
  pname = "bproto";
  inherit (blood) version;

  src = fetchFromGitHub {
    owner = "anomalyco";
    repo = "blood";
    tag = "v${blood.version}";
    hash = "sha256-zrrGGLIhVESmj6Yd/4zyQJtJrrpoHn4gO2+DwNsaMEE=";
  };

  nativeBuildInputs = [ blood ];

  buildPhase = ''
    runHook preBuild
    export HOME=$TMPDIR
    blood build bproto.main -o bproto
    runHook postBuild
  '';

  installPhase = ''
    runHook preInstall
    install -Dm755 bproto $out/bin/bproto
    runHook postInstall
  '';

  meta = {
    description = "Protobuf schema binding generator for Blood";
    homepage = "https://github.com/anomalyco/blood/tree/main/apps/bproto";
    license = blood.meta.license;
    mainProgram = "bproto";
  };
}
