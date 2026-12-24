# From its release: Argo CD's repo server renders with Helm 4 (v3.5.5 ships 4.2.1), nixpkgs a newer one, and Helm 3's
# values merge differed (a parent's null removes a subchart default in Helm 3, not in Helm 4: Kyverno's PodDisruptionBudget
# rendered here and failed in production). Keep it at the version Argo CD's image ships: `helm version` in its repo server
{ lib, stdenv, fetchurl }:

let
  version = "4.2.1";
  assets = {
    x86_64-linux = { arch = "amd64"; hash = "sha256-R53Kg25bRei9IiQAxVkbDjpkc3jwP/lllxgNuXwX/a4="; };
    aarch64-linux = { arch = "arm64"; hash = "sha256-WWuac9Nmwecs5n1ZXCKAVIDjCRRZOq+8n1R2lOcoFNs="; };
  };
  asset = assets.${stdenv.hostPlatform.system};
in
stdenv.mkDerivation {
  pname = "helm";
  inherit version;

  src = fetchurl {
    url = "https://get.helm.sh/helm-v${version}-linux-${asset.arch}.tar.gz";
    inherit (asset) hash;
  };

  dontBuild = true;
  dontStrip = true;

  installPhase = ''
    install -Dm755 helm $out/bin/helm
  '';

  meta.platforms = lib.attrNames assets;
}
