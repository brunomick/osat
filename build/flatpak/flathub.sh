#!/bin/sh
# Arma en <salida> los archivos del repo de osat en Flathub (github.com/flathub/io.github.brunomick.osat) para
# una versión: el manifiesto con el tag como fuente (en vez de la carpeta del repo) y las dependencias de Go y
# npm regeneradas. Lo corre el workflow de release con cada versión estable; se corre desde la raíz del repo:
#
#   sh build/flatpak/flathub.sh v1.4.0 <commit del tag> <salida>
set -eu
cd "$(dirname "$0")/../.."

tag=${1:?Uso: sh build/flatpak/flathub.sh <tag> <commit> <salida>}
commit=${2:?Uso: sh build/flatpak/flathub.sh <tag> <commit> <salida>}
out=${3:?Uso: sh build/flatpak/flathub.sh <tag> <commit> <salida>}

v=${tag#v}
if ! grep -q "<release version=\"$v\"" build/flatpak/io.github.brunomick.osat.metainfo.xml; then
  echo "Falta <release version=\"$v\"> en build/flatpak/io.github.brunomick.osat.metainfo.xml." >&2
  exit 1
fi

go run ./build/flatpak/fuentes
mkdir -p "$out"
cp build/flatpak/modules.txt build/flatpak/go-sources.json build/flatpak/npm-sources.json "$out/"
# Solo x86_64, como los .deb y .rpm: npm-sources.json trae los binarios de esbuild y rollup de x64 y nada más.
printf '{\n  "only-arches": ["x86_64"]\n}\n' > "$out/flathub.json"

# La fuente "type: dir" (con su lista skip) pasa a ser el tag de osat en GitHub.
awk -v tag="$tag" -v commit="$commit" '
  /^      - type: dir$/ {
    print "      - type: git"
    print "        url: https://github.com/brunomick/osat.git"
    print "        tag: " tag
    print "        commit: " commit
    skip = 1
    next
  }
  skip && /^      - / { skip = 0 }
  !skip
' build/flatpak/io.github.brunomick.osat.yml > "$out/io.github.brunomick.osat.yml"

if grep -q "type: dir" "$out/io.github.brunomick.osat.yml" || ! grep -q "commit: $commit" "$out/io.github.brunomick.osat.yml"; then
  echo "No se pudo cambiar la fuente del manifiesto." >&2
  exit 1
fi
echo "Listo: $out"
