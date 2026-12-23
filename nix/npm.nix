{
  lib,
  stdenvNoCC,
  nodejs,
  jq,
  tdl-portable,
  tdl-gen-mermaid,
  tdl-js,
  version,
}:
let
  # tdl-portable's GOOS/GOARCH to npm's os/cpu, which name the platform packages.
  npmOS = {
    linux = "linux";
    darwin = "darwin";
    windows = "win32";
  };
  cpu = {
    amd64 = "x64";
    arm64 = "arm64";
  };
  platforms = map (
    target:
    let
      parts = lib.splitString "/" target;
      goos = builtins.elemAt parts 0;
      arch = builtins.elemAt parts 1;
      os = npmOS.${goos};
    in
    {
      dir = "${goos}-${arch}";
      inherit os;
      cpu = cpu.${arch};
      name = "@unmango/tdl-${os}-${cpu.${arch}}";
    }
  ) tdl-portable.targets;
in
# The nine npm packages, packed: @unmango/tdl, the shim, one package per
# platform carrying tdl-portable's binaries and tdl-gen-mermaid,
# @unmango/tdl-typescript, the content mapper's manifest, and
# @unmango/remark-tdl-mermaid, the remark plugin tdl-js builds, depending on
# @unmango/tdl at this version. The release publishes these tarballs, and
# checks.npm-tdl installs them, so what is tested is what ships.
stdenvNoCC.mkDerivation {
  pname = "tdl-npm";
  inherit version;

  src = lib.fileset.toSource {
    root = ../npm;
    fileset = lib.fileset.unions [
      ../npm/tdl
      ../npm/tdl-typescript
    ];
  };

  nativeBuildInputs = [
    nodejs
    jq
  ];

  passthru = { inherit platforms; };

  buildPhase = ''
    runHook preBuild
    export HOME=$TMPDIR npm_config_cache=$TMPDIR/npm-cache

    for pkg in tdl tdl-typescript; do
      have=$(jq -r .version $pkg/package.json)
      [ "$have" = "$version" ] || {
        echo "npm/$pkg/package.json is version $have, but the flake is $version" >&2
        exit 1
      }
      have=$(jq -r '.dependencies["@unmango/tdl"] // $v' --arg v "$version" $pkg/package.json)
      [ "$have" = "$version" ] || {
        echo "npm/$pkg/package.json depends on @unmango/tdl $have, but the flake is $version" >&2
        exit 1
      }
      mkdir -p $NIX_BUILD_TOP/packages/$pkg
      cp -r $pkg/. $NIX_BUILD_TOP/packages/$pkg
      chmod -R u+w $NIX_BUILD_TOP/packages/$pkg
    done

    ${lib.concatMapStrings (p: ''
      dir=$NIX_BUILD_TOP/packages/${p.dir}
      mkdir -p $dir/bin
      cp ${tdl-portable}/${p.dir}/* ${tdl-gen-mermaid.portable}/${p.dir}/* $dir/bin/
      chmod -R u+w $dir
      jq -n --arg version "$version" \
        --slurpfile base tdl/package.json \
        '{
          name: "${p.name}",
          version: $version,
          description: "The tdl, tdl-gen-typescript, and tdl-gen-mermaid binaries for ${p.os} ${p.cpu}, installed by @unmango/tdl",
          license: $base[0].license,
          repository: $base[0].repository,
          homepage: $base[0].homepage,
          os: ["${p.os}"],
          cpu: ["${p.cpu}"],
          files: ["bin"],
          preferUnplugged: true
        }' > $dir/package.json
      jq --arg version "$version" \
        '.optionalDependencies["${p.name}"] = $version' \
        $NIX_BUILD_TOP/packages/tdl/package.json > package.json.tmp
      mv package.json.tmp $NIX_BUILD_TOP/packages/tdl/package.json
    '') platforms}

    remark=$NIX_BUILD_TOP/packages/remark-tdl-mermaid
    built=${tdl-js}/lib/tdl-js/remark-tdl-mermaid
    have=$(jq -r .version $built/package.json)
    [ "$have" = "$version" ] || {
      echo "js/remark-tdl-mermaid/package.json is version $have, but the flake is $version" >&2
      exit 1
    }
    mkdir -p $remark/dist
    cp $built/README.md $remark/
    cp -r $built/dist/src $remark/dist/src
    jq --arg version "$version" '.dependencies["@unmango/tdl"] = $version | del(.devDependencies)' \
      $built/package.json > $remark/package.json
    chmod -R u+w $remark

    mkdir -p $NIX_BUILD_TOP/tarballs
    for dir in $NIX_BUILD_TOP/packages/*; do
      npm pack --offline --pack-destination $NIX_BUILD_TOP/tarballs "$dir"
    done
    runHook postBuild
  '';

  installPhase = ''
    runHook preInstall
    mkdir -p $out
    cp $NIX_BUILD_TOP/tarballs/*.tgz $out/
    runHook postInstall
  '';

  # Darwin binaries are signed by the Go linker and bun; leave every byte as
  # built.
  dontFixup = true;

  meta = {
    description = "The @unmango/tdl, @unmango/tdl-typescript, and @unmango/remark-tdl-mermaid npm packages, packed";
    homepage = "https://github.com/UnstoppableMango/tdl";
    license = lib.licenses.mit;
  };
}
