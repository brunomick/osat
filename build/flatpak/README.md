# osat como Flatpak (Flathub)

- `io.github.brunomick.osat.yml`: el manifiesto. Runtime GNOME 51 (trae GTK 3 y WebKitGTK 4.1) con Go y
  Node de las extensiones del SDK. Compila sin red, como pide Flathub.
- `go-sources.json`, `modules.txt`, `npm-sources.json`: las dependencias de Go (módulos del proxy de Go) y de
  npm (los .tgz del `package-lock.json`). Se regeneran cada vez que cambian `go.sum` o
  `frontend/package-lock.json`:

  ```bash
  go run ./build/flatpak/fuentes
  ```

- `io.github.brunomick.osat.metainfo.xml`: la ficha de la tienda (descripción en inglés y español, capturas de
  `site/assets/flathub/`, notas de versión). Cada versión estable agrega su `<release>`.
- `io.github.brunomick.osat.desktop` e `icons/`: el acceso del menú y los íconos de 256 y 512 px.

## Acceso completo

osat pide `--filesystem=host`, `host-etc`, el agente SSH, el llavero (Secret Service) y
`--talk-name=org.freedesktop.Flatpak`: la terminal de este equipo y el ProxyCommand se abren en el sistema
con `flatpak-spawn --host` (ver `internal/sandbox`), y los datos quedan en `~/.config/osat`, los mismos que
con el .deb. Flathub tiene que aprobar la excepción de `flatpak-spawn` (el linter la marca:
`finish-args-flatpak-spawn-access`).

## Compilar y probar

Con `flatpak`, `flatpak-builder` y, desde Flathub, `org.gnome.Sdk//51`,
`org.freedesktop.Sdk.Extension.golang//26.08`, `org.freedesktop.Sdk.Extension.node22//26.08` y
`org.flatpak.Builder`:

```bash
flatpak-builder --user --install --force-clean builddir build/flatpak/io.github.brunomick.osat.yml
flatpak run io.github.brunomick.osat
flatpak run --command=flatpak-builder-lint org.flatpak.Builder manifest build/flatpak/io.github.brunomick.osat.yml
flatpak run --command=flatpak-builder-lint org.flatpak.Builder builddir builddir
```

En WSL hay que agregar `--env=XDG_SESSION_TYPE=wayland` a `flatpak run`: WSLg no la define, y sin ella
Wails fuerza X11, que Flatpak no da cuando hay Wayland.
