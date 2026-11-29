<p align="center">
  <img src="site/assets/readme-header.png" alt="osat · Cada sesión remota. Una sola ventana." width="100%">
</p>

<p align="center">
  <a href="https://github.com/brunomick/osat/releases/latest"><img alt="Última versión" src="https://img.shields.io/github/v/release/brunomick/osat?style=flat-square&color=3ddc6f&labelColor=1c1c1c"></a>
  <a href="LICENSE"><img alt="Licencia: GPL-3.0-or-later" src="https://img.shields.io/badge/license-GPL--3.0--or--later-3ddc6f?style=flat-square&labelColor=1c1c1c"></a>
  <img alt="Windows · Linux · macOS" src="https://img.shields.io/badge/platform-Windows%20%C2%B7%20Linux%20%C2%B7%20macOS-ececec?style=flat-square&labelColor=1c1c1c">
</p>

<p align="center">
  <a href="README.md">English</a> · <b>Español</b> · <a href="https://brunomick.github.io/osat/?lang=es">Sitio web</a>
</p>

**osat** es un cliente SSH, SFTP y de escritorio remoto (RDP y VNC) libre y gratuito para Windows, Linux y macOS, con una beta para Android. Terminales, archivos, escritorios remotos y consolas web quedan uno al lado del otro en pestañas en mosaico, y las contraseñas se guardan en el llavero del sistema.

![osat con dos terminales SSH y un explorador SFTP en mosaico en una sola ventana](site/assets/screenshot-dark-es.webp)

## Funcionalidades

- **Terminal SSH** con claves, doble factor, agentes y saltos por bastión. Se reconecta sola y guarda la sesión como texto.
- **SFTP** con arrastrar y soltar, búsqueda, sincronización de carpetas, transferencias que se retoman y edición como root.
- **Escritorio remoto**: RDP (también a través de un RD Gateway) y VNC, dentro de una pestaña y sin instalar nada más.
- **Reenvío de puertos**: local, remoto, SOCKS y Kubernetes, con atajos para las bases de datos de siempre.
- **Mosaico y espacios de trabajo**: dividí la ventana como quieras y seguí donde lo dejaste.
- **Snippets y broadcast**: comandos guardados con variables, en una terminal o en varias a la vez.
- **Importa** de PuTTY, WinSCP, mRemoteNG y OpenSSH, y exporta todo a un archivo `.osat` cifrado para llevarlo a otra PC.
- **Sitios web y navegador integrado** para tus consolas web y para ver los puertos de un servidor.
- **Claude MCP**: dejá que [Claude Code](https://claude.com/claude-code) trabaje en las terminales que elijas compartir.
- **Seguro por defecto**: huellas de host verificadas, contraseñas en el llavero y bloqueo opcional (o Windows Hello).
- **Se actualiza sola**: cuando sale una versión nueva, osat te muestra qué trae y la instala con un clic.
- **18 temas**, oscuros y claros, en español o inglés.

<table>
  <tr>
    <td><img src="site/assets/screenshot-snippets-es.webp" alt="Panel de snippets sobre una terminal"></td>
    <td><img src="site/assets/screenshot-sites-es.webp" alt="Sitios de administración guardados y un panel de hosting abierto en una pestaña"></td>
  </tr>
  <tr>
    <td align="center"><sub>Snippets, a un atajo de distancia</sub></td>
    <td align="center"><sub>Tus paneles de administración, al lado de tus servidores</sub></td>
  </tr>
</table>

## Descarga

Bajá el archivo de tu sistema de la **[última versión](https://github.com/brunomick/osat/releases/latest)**:

| Sistema | Archivo | Cómo instalarlo |
|---|---|---|
| **Windows** 10 y 11 | `…-windows-x64-setup.exe` | Ejecutá el instalador. Si Windows dice que la app no es conocida: *Más información → Ejecutar de todas formas*. También hay un `…-portable.zip` que anda sin instalar. |
| **Linux**: Ubuntu 22.04+, Debian 12+, Mint y derivados | `…-linux-x64.deb` | `sudo apt install ./osat-*.deb` (o abrilo con el centro de software). Agrega el repositorio de osat: las versiones nuevas llegan con las actualizaciones del sistema. |
| **Linux**: Fedora, openSUSE | `…-linux-x64.rpm` | `sudo rpm --import https://brunomick.github.io/osat/osat.asc` y después `sudo dnf install ./osat-*.rpm` (o `sudo zypper install ./osat-*.rpm`). Agrega el repositorio de osat: las versiones nuevas llegan con las actualizaciones del sistema. |
| **Linux**: otras distribuciones | `…-linux-x64.tar.gz` | Instalá WebKitGTK 4.1 (en Debian y Ubuntu, `sudo apt install libwebkit2gtk-4.1-0`) y después `tar xzf osat-*.tar.gz && sh osat-linux/instalar.sh`. osat no necesita `sudo`, aparece en el menú de aplicaciones y se actualiza solo. |

**En Windows, desde PowerShell**, un comando baja el instalador de la última versión, lo compara con el de la release e instala osat para tu usuario (sin permisos de administrador):

```powershell
irm https://brunomick.github.io/osat/install.ps1 | iex
```

**En Linux, un solo comando hace todo** (en cualquier distribución): elige el paquete de tu sistema, lo instala con apt, dnf o zypper y agrega el repositorio de osat. En otras distribuciones instala el `.tar.gz` para tu usuario.

```bash
curl -fsSL https://brunomick.github.io/osat/install.sh | sh
```
| **macOS** (Apple silicon e Intel) | `…-macos-universal.zip` | Descomprimilo y mové osat a *Aplicaciones*. La app no está firmada: la primera vez macOS la bloquea; intentá abrirla, cerrá el aviso y andá a *Ajustes del Sistema → Privacidad y seguridad → Abrir de todos modos*. |

- **Android (beta)**: terminal SSH y SFTP. Por ahora se compila desde el código: ver [android/README.md](android/README.md).

## Compilar

Hace falta Go 1.26+, Node.js 18+ y la CLI de Wails:

```bash
go install github.com/wailsapp/wails/v2/cmd/wails@v2.16.0
wails dev     # la app con recarga en caliente (en Linux, agregá -tags webkit2_41)
wails build   # → build/bin/osat(.exe)
```

Tests: `go test ./internal/...` y `cd frontend && npm test`. Los requisitos de cada sistema, el paquete para Linux, los atajos, el puente con Claude Code, la estructura del proyecto y las notas de diseño están en [docs/desarrollo.md](docs/desarrollo.md).

## Tus datos

Las conexiones, los ajustes y los logs se guardan en `%APPDATA%\osat\` (Windows), `~/Library/Application Support/osat/` (macOS) o `~/.config/osat/` (Linux). Las contraseñas nunca se escriben ahí, y el log nunca registra contraseñas, claves ni lo que escribís.

## Contribuir

Los reportes de errores, las ideas y los pull requests son bienvenidos: ver [CONTRIBUTING.md](.github/CONTRIBUTING.md). Las vulnerabilidades se reportan en privado, como dice [SECURITY.md](.github/SECURITY.md).

## Licencia

[GPL-3.0 o posterior](LICENSE). Copyright (C) 2026 Bruno Mick. Las licencias de terceros están en [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
