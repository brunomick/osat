#!/bin/sh
# Installs osat on Linux:
#
#   curl -fsSL https://brunomick.github.io/osat/install.sh | sh
#
# On Debian, Ubuntu, Mint, Fedora, openSUSE and their derivatives it installs osat's .deb or .rpm with the
# system's package manager (apt, dnf or zypper), which also adds osat's repository: new versions then come
# with the system updates. On other distributions it installs the .tar.gz for this user (~/.local), and
# osat updates itself.
#
# Source: https://github.com/brunomick/osat/blob/main/site/install.sh
# OSAT_URL replaces the address of the packages (to test against a local copy of the site).
set -eu

# Everything is inside main, called on the last line: if the download is cut halfway, nothing runs.
main() {
  base=${OSAT_URL:-https://brunomick.github.io/osat}
  case "${LC_ALL:-${LC_MESSAGES:-${LANG:-}}}" in es*) es=1 ;; *) es= ;; esac

  [ "$(uname -s)" = Linux ] ||
    die "Este instalador es para Linux. Para Windows y macOS, bajá osat de https://github.com/brunomick/osat/releases/latest" \
      "This installer is for Linux. For Windows and macOS, download osat from https://github.com/brunomick/osat/releases/latest"
  [ "$(uname -m)" = x86_64 ] ||
    die "osat para Linux es solo para x86_64 (este equipo es $(uname -m))." \
      "osat for Linux is only for x86_64 (this computer is $(uname -m))."

  if [ "$(id -u)" -eq 0 ]; then
    sudo=
  elif command -v sudo > /dev/null 2>&1; then
    sudo=sudo
  else
    die "Hace falta sudo para instalar osat (o correr esto como root)." \
      "sudo is needed to install osat (or run this as root)."
  fi

  tmp=$(mktemp -d)
  trap 'rm -rf "$tmp"' EXIT
  chmod 755 "$tmp" # apt reads the package as its own user (_apt)

  if command -v apt-get > /dev/null 2>&1; then
    say "Instalando osat con apt..." "Installing osat with apt..."
    get "$base/osat.deb" "$tmp/osat.deb"
    $sudo apt-get update -qq || say "apt-get update falló; se sigue igual." "apt-get update failed; going on anyway."
    $sudo env DEBIAN_FRONTEND=noninteractive apt-get install -y "$tmp/osat.deb"
    done_system
  elif command -v dnf > /dev/null 2>&1 || command -v zypper > /dev/null 2>&1; then
    get "$base/osat.rpm" "$tmp/osat.rpm"
    get "$base/osat.asc" "$tmp/osat.asc"
    $sudo rpm --import "$tmp/osat.asc"
    if command -v dnf > /dev/null 2>&1; then
      say "Instalando osat con dnf..." "Installing osat with dnf..."
      $sudo dnf install -y "$tmp/osat.rpm"
    else
      say "Instalando osat con zypper..." "Installing osat with zypper..."
      $sudo zypper --non-interactive install "$tmp/osat.rpm"
    fi
    done_system
  else
    install_tarball
  fi
}

# Other distributions: the .tar.gz of the latest version, installed for this user by its instalar.sh.
install_tarball() {
  if ! ldconfig -p 2> /dev/null | grep -q 'libwebkit2gtk-4.1.so.0'; then
    die "Falta WebKitGTK 4.1. Instalalo con el gestor de paquetes de tu distribución (en Arch: sudo pacman -S webkit2gtk-4.1) y volvé a correr este comando." \
      "WebKitGTK 4.1 is missing. Install it with your distribution's package manager (on Arch: sudo pacman -S webkit2gtk-4.1) and run this command again."
  fi
  say "Instalando osat para este usuario (~/.local)..." "Installing osat for this user (~/.local)..."
  get https://api.github.com/repos/brunomick/osat/releases/latest "$tmp/latest.json"
  url=$(grep -o '"browser_download_url": *"https://[^"]*-linux-x64\.tar\.gz"' "$tmp/latest.json" | sed 's/.*"\(https:[^"]*\)"$/\1/' | head -n 1)
  [ -n "$url" ] || die "La última versión de osat no trae el paquete para Linux." "The latest osat version has no Linux package."
  get "$url" "$tmp/osat.tar.gz"
  tar xzf "$tmp/osat.tar.gz" -C "$tmp"
  sh "$tmp/osat-linux/instalar.sh"
}

done_system() {
  say "Listo: buscá \"OSAT\" en el menú de aplicaciones. Las versiones nuevas llegan con las actualizaciones del sistema." \
    "Done: look for \"OSAT\" in your applications menu. New versions come with your system updates."
}

get() {
  curl -fsSL -o "$2" "$1" || die "No se pudo bajar $1" "Could not download $1"
}

say() { if [ -n "$es" ]; then printf '%s\n' "$1"; else printf '%s\n' "$2"; fi; }

die() {
  say "$1" "$2" >&2
  exit 1
}

main "$@"
