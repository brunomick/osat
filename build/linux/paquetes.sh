#!/bin/sh
# Arma los paquetes .deb y .rpm de osat con el programa ya compilado en build/bin/osat (ver empaquetar.sh).
# Lo corre el workflow de release (.github/workflows/release.yml); se puede correr en Linux desde cualquier
# carpeta del repo, con nfpm, gpg y objdump:
#
#   OSAT_GPG_KEY="$(cat clave-privada.asc)" sh build/linux/paquetes.sh 1.3.0
#
# OSAT_GPG_KEY es la clave privada del repositorio de Linux (sin passphrase; ver docs/desarrollo.md): firma
# el .rpm, y su parte pública va adentro de los dos paquetes para que apt y dnf acepten el repositorio.
# Deja build/bin/osat-v<versión>-linux-x64.deb y .rpm.
set -eu
cd "$(dirname "$0")/../.."

version=${1:?Falta la versión, sin la v: sh build/linux/paquetes.sh 1.3.0}
: "${OSAT_GPG_KEY:?Falta OSAT_GPG_KEY, la clave privada del repositorio de Linux}"

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

# La clave, en un llavero aparte que se borra al terminar.
export GNUPGHOME="$tmp/gnupg"
mkdir -m 700 "$GNUPGHOME"
printf '%s\n' "$OSAT_GPG_KEY" | gpg --batch --quiet --import
fprs=$(gpg --batch --with-colons --list-secret-keys | awk -F: '$1 == "sec" {s = 1} $1 == "fpr" && s {print $10; s = 0}')
if [ "$(printf '%s\n' "$fprs" | grep -c .)" -ne 1 ]; then
  echo "OSAT_GPG_KEY tiene que traer exactamente una clave privada." >&2
  exit 1
fi
fpr=$fprs
gpg --batch --export "$fpr" > "$tmp/osat-archive-keyring.gpg"
gpg --batch --armor --export "$fpr" > "$tmp/osat-archive-keyring.asc"
gpg --batch --armor --export-secret-keys "$fpr" > "$tmp/clave.asc"

# La glibc más nueva que pide el binario (compilado en un Ubuntu reciente): el paquete la exige, así no se
# instala donde osat no abriría.
glibc=$(objdump -T build/bin/osat | grep -o 'GLIBC_[0-9][0-9.]*' | sed 's/^GLIBC_//' | sort -uV | tail -n 1)
if [ -z "$glibc" ]; then
  echo "No se pudo leer qué glibc pide build/bin/osat." >&2
  exit 1
fi
echo "glibc mínima: $glibc"

export OSAT_VERSION="$version" GLIBC_MIN="$glibc" OSAT_KEYDIR="$tmp"
# El .rpm lo firma la clave principal (no una subclave): así lo verifica también rpm viejo.
export RPM_KEY_FILE="$tmp/clave.asc" RPM_KEY_ID="$(printf '%s' "$fpr" | tail -c 16)"
for fmt in deb rpm; do
  nfpm package --config build/linux/nfpm.yaml --packager "$fmt" --target "build/bin/osat-v$version-linux-x64.$fmt"
done
