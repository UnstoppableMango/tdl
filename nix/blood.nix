{
  blood,
  cacert,
  git,
  lib,
  stdenvNoCC,
  version,
}:
let
  manifests = lib.fileset.unions [
    ../blood/workspace.blood
    ../blood/package.lock
    (lib.fileset.fileFilter (f: f.name == "package.blood") ../blood)
  ];

  # The packages package.lock pins, fetched into a package cache the build
  # reads offline.
  deps = stdenvNoCC.mkDerivation {
    name = "tdl-blood-deps";
    src = lib.fileset.toSource {
      root = ../blood;
      fileset = manifests;
    };
    nativeBuildInputs = [
      blood
      git
    ];
    # As fetchgit takes its certificates.
    impureEnvVars = lib.fetchers.proxyImpureEnvVars ++ [ "NIX_GIT_SSL_CAINFO" ];
    buildPhase = ''
      export HOME=$TMPDIR BLOOD_PKG_CACHE=$out
      export GIT_SSL_CAINFO=''${NIX_GIT_SSL_CAINFO:-${cacert}/etc/ssl/certs/ca-bundle.crt}
      blood pkg fetch
      # The clone it fetched from; the build needs only what it staged.
      rm -rf $out/git
    '';
    dontInstall = true;
    outputHashMode = "recursive";
    outputHash = "sha256-P0x2/dlDnqy3sIKDmncuziCxF0CIIwU/rpnZn7nvGP8=";
  };
in
stdenvNoCC.mkDerivation {
  pname = "tdl-blood";
  inherit version;

  # The debug port's tests replay testdata/plugin.
  src = lib.fileset.toSource {
    root = ../.;
    fileset = lib.fileset.unions [
      ../blood
      ../testdata/plugin
    ];
  };

  nativeBuildInputs = [ blood ];

  env.BLOOD_OFFLINE = "1";

  buildPhase = ''
    runHook preBuild
    # blood refuses a cache another user owns.
    export HOME=$TMPDIR BLOOD_PKG_CACHE=$TMPDIR/pkgs
    cp -r ${deps} $BLOOD_PKG_CACHE
    cd blood
    blood build tdl.plugin.debug.main -o tdl-gen-blood_debug
    runHook postBuild
  '';

  doCheck = true;
  checkPhase = ''
    runHook preCheck
    blood test
    runHook postCheck
  '';

  installPhase = ''
    runHook preInstall
    install -Dm755 tdl-gen-blood_debug $out/bin/tdl-gen-blood_debug
    runHook postInstall
  '';

  passthru = { inherit deps; };

  meta = {
    description = "The TDL backends written on the Blood plugin SDK: the debug port";
    homepage = "https://github.com/UnstoppableMango/tdl";
    mainProgram = "tdl-gen-blood_debug";
    license = lib.licenses.mit;
  };
}
