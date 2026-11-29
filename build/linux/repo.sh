#!/bin/sh
# Arma el repositorio de Linux de osat con los .deb y .rpm de una carpeta: <salida>/apt (apt: Debian, Ubuntu,
# Mint...), <salida>/rpm (dnf y zypper: Fedora, openSUSE...) y la clave pública en <salida>/osat.asc. Lo
# corre el workflow de Pages (.github/workflows/pages.yml) con los paquetes de las últimas versiones; los
# paquetes instalan este repositorio (build/linux/repo/), y desde ahí osat se actualiza con el sistema.
#
#   OSAT_GPG_KEY="$(cat clave-privada.asc)" sh build/linux/repo.sh paquetes/ _site/
#
# Necesita gpg, apt-ftparchive (apt-utils) y createrepo_c. OSAT_GPG_KEY es la misma clave de paquetes.sh.
set -eu

in=${1:?Uso: sh build/linux/repo.sh <carpeta con los paquetes> <salida>}
out=${2:?Uso: sh build/linux/repo.sh <carpeta con los paquetes> <salida>}
: "${OSAT_GPG_KEY:?Falta OSAT_GPG_KEY, la clave privada del repositorio de Linux}"

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

export GNUPGHOME="$tmp/gnupg"
mkdir -m 700 "$GNUPGHOME"
printf '%s\n' "$OSAT_GPG_KEY" | gpg --batch --quiet --import
fprs=$(gpg --batch --with-colons --list-secret-keys | awk -F: '$1 == "sec" {s = 1} $1 == "fpr" && s {print $10; s = 0}')
if [ "$(printf '%s\n' "$fprs" | grep -c .)" -ne 1 ]; then
  echo "OSAT_GPG_KEY tiene que traer exactamente una clave privada." >&2
  exit 1
fi
fpr=$fprs
sign() { gpg --batch --yes --local-user "$fpr" "$@"; }

mkdir -p "$out"
gpg --batch --armor --export "$fpr" > "$out/osat.asc"

# apt: un solo suite (stable) con su componente main, como los repositorios de Debian.
apt="$out/apt"
mkdir -p "$apt/pool/main" "$apt/dists/stable/main/binary-amd64"
cp "$in"/*.deb "$apt/pool/main/"
(
  cd "$apt"
  apt-ftparchive packages pool > dists/stable/main/binary-amd64/Packages
  gzip -9nkf dists/stable/main/binary-amd64/Packages
  # El Release se arma afuera y después se mueve: si no, se listaría a sí mismo a medio escribir.
  apt-ftparchive \
    -o APT::FTPArchive::Release::Origin=osat \
    -o APT::FTPArchive::Release::Label=osat \
    -o APT::FTPArchive::Release::Suite=stable \
    -o APT::FTPArchive::Release::Codename=stable \
    -o APT::FTPArchive::Release::Architectures=amd64 \
    -o APT::FTPArchive::Release::Components=main \
    -o APT::FTPArchive::Release::Description=osat \
    release dists/stable > "$tmp/Release"
  mv "$tmp/Release" dists/stable/Release
)
sign --clearsign --output "$apt/dists/stable/InRelease" "$apt/dists/stable/Release"
sign --armor --detach-sign --output "$apt/dists/stable/Release.gpg" "$apt/dists/stable/Release"

# dnf y zypper: los .rpm (ya firmados por paquetes.sh) y el índice, firmado (repo_gpgcheck=1).
rpm="$out/rpm"
mkdir -p "$rpm"
cp "$in"/*.rpm "$rpm/"
createrepo_c --quiet "$rpm"
sign --armor --detach-sign --output "$rpm/repodata/repomd.xml.asc" "$rpm/repodata/repomd.xml"

echo "Repositorio listo en $out (clave $fpr)"
