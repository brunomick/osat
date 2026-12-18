# Cambios

Todos los cambios importantes de osat se anotan acá.

El formato sigue [Keep a Changelog](https://keepachangelog.com/es-ES/1.1.0/).

## [1.5.0-beta.2] - 2026-12-18

Versión beta: trae cambios que todavía se están probando.

### Agregado

- **La IA puede subir y bajar archivos** por el puente MCP: `upload_file` sube archivos o carpetas de tu PC al servidor de una terminal SSH compartida y `download_file` los baja a tu PC (de entrada, a *Descargas*). Piden permiso como `run_command`, se ven y se cancelan en el panel de transferencias y nunca pisan nada sin preguntarte: si algo ya existe, la IA te avisa y pregunta si reemplazarlo u omitirlo. Lo que la IA mueve en un pedido tiene un límite que elegís en *Configuración → Puente MCP* (10 GB de entrada); tus transferencias no tienen límite. Para que pidan permiso, volvé a copiar las reglas de permisos (o el bloque de opencode o de Codex) de *Configuración → Puente MCP*: las que ya tenías no las nombran. Codex ahora espera hasta 330 s por herramienta.

### Cambiado

- **Configuración abre siempre con todas las categorías plegadas**: ya no recuerda cuáles quedaron desplegadas la última vez.

## [1.5.0-beta.1] - 2026-12-18

Versión beta: trae cambios que todavía se están probando.

### Agregado

- **VPN OpenVPN, junto a WireGuard**: en *Ajustes → VPN* se importa el `.ovpn` junto con los archivos que nombra (`ca.crt`, `cliente.crt`, `cliente.key`, `cliente.p12`, `ta.key`…) o un `.ovpn` con todo adentro, y se completan usuario y contraseña si los pide. Funciona por UDP o TCP, con certificado de cliente (en PEM o en un `.p12` sin contraseña) y/o usuario y contraseña, y con `tls-auth`, `tls-crypt` o `tls-crypt-v2`. Si el `.ovpn` trae `verify-x509-name`, osat comprueba que el servidor sea ese antes de mandarle el usuario y la contraseña. Como WireGuard, es solo para osat: no instala drivers ni toca la red del equipo. Las claves privadas y la contraseña se guardan cifradas. Si el servidor deja de contestar o pide renegociar las claves, osat se vuelve a conectar solo (con la misma IP, las conexiones abiertas siguen).
- **Con WireGuard y OpenVPN configuradas**, el escudo de la barra lateral pregunta cuál activar en un menú; se usa una por vez. En *Ajustes → VPN* se elige cuál está activa.

## [1.4.2] - 2026-12-03

Trae todo lo de las betas 1.4.0-beta.1 y 1.4.1-beta.1 (credenciales propias y gateway por defecto para RDP, instalar en Windows con un comando, pantalla completa con `F11`, ícono de la página en las pestañas de sitios, "Reemplazar clave y conectar" con el `known_hosts` de OpenSSH, destinos locales directos con la VPN) y además:

### Agregado

- **El puente MCP funciona con opencode y Codex**, además de Claude Code: en *Configuración → Puente MCP* elegís el cliente y osat te muestra cómo agregarlo, con su token y las reglas de permisos del modo elegido (lo que solo lee corre sin preguntar y lo demás pide aprobación en el cliente): el comando de Claude Code, el bloque para `opencode.json` o el de `~/.codex/config.toml`.

### Cambiado

- **El puente ya no nombra a Claude**: la sección se llama *Puente MCP* y los textos hablan de la IA o de tu cliente de IA. El botón de compartir de las pestañas pasa a ser una terminal con una chispa, al lado de la "x"; con la terminal compartida, se llena con el color del tema.

## [1.4.1-beta.1] - 2026-12-02

Versión beta: trae cambios que todavía se están probando.

### Corregido

- **"Reemplazar clave y conectar" ya no repite el aviso de que la clave del servidor cambió** cuando la clave vieja estaba en el `known_hosts` de OpenSSH de la PC (`~/.ssh/known_hosts`, de haberse conectado antes con `ssh`): ahora confía en la clave nueva al aceptar el cambio. El `known_hosts` de OpenSSH no se toca.
- **Con la VPN activada, los destinos locales salen directo** (`localhost`, `127.0.0.0/8`, `::1`): por ejemplo, mongosh hacia un `kubectl port-forward` en la PC. Las redes privadas siguen por la VPN.

## [1.4.0-beta.1] - 2026-12-01

Versión beta: trae cambios que todavía se están probando.

### Agregado

- **Credenciales propias para el RD Gateway**: en una conexión RDP, el usuario, el dominio y la contraseña del gateway pueden ser otros que los del equipo (por ejemplo, tu cuenta con doble factor para el gateway y un administrador para el servidor). Cada uno puede usar las credenciales por defecto. Sin usuario del gateway, se usan las del equipo, como hasta ahora. El formulario separa en recuadros las credenciales del equipo y el gateway. Al importar de mRemoteNG se traen las credenciales propias del gateway.
- **Gateway por defecto**: en *Configuración → Credenciales por defecto* se carga un RD Gateway con sus credenciales, y cada conexión RDP elige *Sin gateway*, *Gateway por defecto* o *Manual*. Cambiarlo en *Configuración* lo cambia en todas las conexiones que lo usan.
- **Instalar en Windows con un comando**: en PowerShell, `irm https://brunomick.github.io/osat/install.ps1 | iex`.
- **Pantalla completa**: `F11` pone osat en pantalla completa y otro `F11` lo vuelve a la ventana (en macOS, `Ctrl+Cmd+F`). Anda también con el foco en un escritorio remoto o en un sitio web.
- **Ícono de la página en las pestañas de sitios**: cada pestaña muestra el ícono de la página abierta en lugar del globo, aunque el sitio no esté guardado.

### Corregido

- **El relleno de credenciales de los sitios saltea los campos señuelo** que algunas páginas esconden fuera de la pantalla (como el login de usuario IAM de Huawei Cloud): antes rellenaba ahí y solo acertaba la cuenta.

### Quitado

- **El Flatpak**: osat no va a estar en Flathub. En Linux se instala con el `.deb`, el `.rpm`, el instalador de un comando o el `.tar.gz`.

## [1.3.2] - 2026-11-29

### Corregido

- **mongosh en el Flatpak**: osat lo busca en tu sistema (antes decía que no estaba instalado), y los scripts de varias líneas que manda Claude llegan bien.
- **Instalado con el `.deb`, el `.rpm` o desde Flathub, osat ya no avisa de una versión nueva al abrirse**: el aviso lo dan las actualizaciones del sistema o la tienda, cuando la versión ya está. *Buscar actualizaciones* en *Configuración* sigue diciendo si hay una.

## [1.3.1] - 2026-11-29

### Agregado

- **osat como Flatpak**, para llegar a Flathub y a las tiendas de software de Linux (GNOME Software, Discover). La terminal de este equipo y el ProxyCommand se abren en tu sistema, con tus programas, y las conexiones son las mismas que con el `.deb` o el `.rpm`. Las actualizaciones llegan por la tienda.

## [1.3.0] - 2026-11-29

Trae todo lo de la beta 1.3.0-beta.1 (proxy y ProxyCommand, `known_hosts` de OpenSSH, algoritmos antiguos, generar claves SSH, permisos y vista previa de imágenes en el explorador de archivos, actualizaciones firmadas) y además:

### Agregado

- **Paquetes .deb y .rpm para Linux**: en Ubuntu, Debian, Mint, Fedora, openSUSE y derivados, osat se instala con el paquete de tu sistema, o con un solo comando en cualquier distribución: `curl -fsSL https://brunomick.github.io/osat/install.sh | sh`. El paquete trae todo lo que necesita, WebKitGTK incluido, y agrega el repositorio de osat: las versiones nuevas llegan con las actualizaciones del sistema, y osat ya no ofrece bajarlas. El `.tar.gz` sigue para las demás distribuciones.

## [1.3.0-beta.1] - 2026-11-29

Versión beta: trae cambios que todavía se están probando.

### Agregado

- **Proxy y ProxyCommand** en las conexiones SSH (*Opciones avanzadas*): la conexión puede pasar por un proxy SOCKS5 o HTTP (`socks5://host:puerto` o `http://host:puerto`) o abrirse con un comando de esta PC, como el `ProxyCommand` de OpenSSH (`%h`, `%p` y `%r` son el host, el puerto y el usuario). Al importar de OpenSSH, el `ProxyCommand` ahora se trae.
- **osat usa también el `known_hosts` de OpenSSH** (`~/.ssh/known_hosts`) para verificar los servidores: si ya confiaste en uno con `ssh`, osat no vuelve a preguntar, y si su clave cambió, avisa. osat no escribe nunca en ese archivo.
- **Permitir algoritmos antiguos** (*Opciones avanzadas*): para switches, routers y servidores viejos que solo hablan algoritmos inseguros, como `diffie-hellman-group1-sha1` o `ssh-rsa` con SHA-1. Con un servidor moderno se sigue usando uno seguro. Al importar de OpenSSH se activa solo si el Host los pide.
- **Generar claves SSH**: *Generar…*, junto a *Examinar*, crea una clave ed25519 en tu carpeta `.ssh`, con passphrase opcional, y muestra la clave pública para copiarla al servidor. Nunca pisa una clave que ya exista.
- **Permisos en el explorador de archivos**: casillas de leer, escribir y ejecutar para dueño, grupo y otros, setuid, setgid y sticky, el número en octal, y el dueño y el grupo. Si el servidor no te deja cambiar algo, osat ofrece hacerlo como root.
- **Vista previa de imágenes**: doble clic en una imagen del servidor (`.png`, `.jpg`, `.gif`, `.webp`, `.svg`…) la muestra, con su tamaño y dimensiones, hasta 20 MB.
- **Rellenar con cualquier credencial**: en el panel de credenciales de los sitios, *Rellenar* aparece en todas. Las del sitio se ven en color y las demás sin color.

### Cambiado

- **El puente con Claude viene apagado** en las instalaciones nuevas: no abre ningún puerto hasta que lo encendés en *Configuración → Claude MCP*. Si ya lo tenías encendido, sigue igual.
- **Los comandos de solo lectura del puente con Claude** piden las opciones después del subcomando (`kubectl get pods -n prod`, no `kubectl -n prod get pods`). En PowerShell y cmd no se aceptan como de solo lectura: Claude tiene que pedirte permiso.
- **El relleno automático de los sitios va solo por https** (o en esta PC). En una página http se abre el panel de credenciales y decidís vos.

### Seguridad

- **Actualizaciones firmadas**: cada versión se publica con una firma, y a partir de esta osat solo instala actualizaciones con una firma válida. Si alguien cambiara un archivo de una versión publicada, osat no lo instala.
- **Filtro de solo lectura del puente con Claude**: ya no se puede saltear partiendo nombres con comillas (`~/'.ss'h/id_''rsa`) ni poniendo una opción con valor antes del subcomando (`kubectl -n get delete …`), y se vedan más opciones que escriben o cambian algo (`ss -D`, `dmesg -n`, `sysctl -f`, `tree -R`, la `e` de `ps`).
- **Antes de escribir un comando, el puente borra lo que quedó escrito en el prompt**, así un comando de Claude nunca se suma a algo a medio escribir.
- **Reenvío del agente SSH con confirmación**: cada vez que el servidor quiere firmar con tu agente, osat pregunta (esta vez, hasta cerrar la conexión o rechazar). El servidor ya no puede agregar, borrar ni bloquear claves de tu agente.
- **Las claves que trae un `.osat` se guardan protegidas** en Windows, como el resto de los secretos: solo las puede abrir tu cuenta en esta PC, aunque no tengan passphrase. Las que ya estaban se protegen al abrir osat.
- **Las credenciales de los sitios ya no se pierden** si la clave que las cifra no se puede abrir un momento: osat avisa en lugar de reemplazarla.
- **Dependencias actualizadas**, entre ellas la de SSH, con arreglos para cortes que podía provocar un servidor.

### Corregido

- **En Windows, actualizar ya no vuelve a crear el acceso directo del escritorio** si lo habías borrado.

## [1.2.1] - 2026-11-27

### Agregado

- **Abrir como root las carpetas sin permiso** en el explorador de archivos. Si el servidor no te deja entrar a una carpeta, osat ofrece abrirla con sudo, igual que ya hacía al editar un archivo, y pide la contraseña si hace falta. Después de aceptar una vez, las otras carpetas sin permiso de esa pestaña se abren así sin volver a preguntar. Necesita el find de GNU en el servidor.

## [1.2.0] - 2026-11-26

### Cambiado

- Ordeno todo el sida.

### Agregado

- **Los sitios guardados muestran el ícono de su página** en la barra lateral, en lugar del globo. osat lo toma de la página al abrirla o al guardarla con la estrella, lo baja sin cookies ni servicios de terceros y lo renueva una vez por semana.
## [1.1.6-beta.1] - 2026-11-26

Versión beta: trae cambios que todavía se están probando.

### Agregado

- **Shells persistentes**: terminales SSH que siguen corriendo en el servidor aunque cierres la pestaña, cierres osat o se corte la red, con tmux por debajo y sin tener que usarlo. Con clic derecho sobre un servidor → *Nueva shell persistente…*, elegís el nombre y listo. Debajo del servidor, en la barra lateral, aparecen todas las del servidor (las tuyas, las de otros osat y las sesiones de tmux armadas a mano), con cuánta gente hay adentro; un clic las vuelve a abrir con el historial reciente y el scroll normal. Se pueden renombrar (renombra la sesión de tmux, todos ven el nombre nuevo), terminar, o abrir *solo para mirar* (tmux 3.1 o más nuevo). Si hay alguien adentro, osat avisa antes de entrar. Los espacios de trabajo y la reconexión automática vuelven a la misma shell. Necesita tmux 3.0 o más nuevo en el servidor.
- **Rellenar el login de los sitios con tus credenciales**: cada credencial tiene ahora un *dominio* (al crearla desde un sitio viene con el de la página). Al abrir el login de un sitio que tiene una sola credencial para su dominio, osat la escribe sola, sin enviar el formulario y sin pisar lo que ya escribiste. Si hay varias, se abre el panel de credenciales para elegir con *Rellenar*. La llave de la barra muestra un punto cuando hay credenciales para la página. Si en un sitio no lo querés, cerrá el panel: en esa pestaña no vuelve a rellenar ni a abrirse solo.

### Cambiado

- **Las credenciales de los sitios van en un panel al costado de la página**, que se achica sin quedar tapada, en lugar de la franja de arriba. Muestra todas: primero las de la página, con cuenta, usuario y contraseña para copiar. Desde ahí se agregan, editan y borran.

### Seguridad

- **Las credenciales de los sitios se guardan cifradas** en el almacén de credenciales del sistema, con una clave propia de esta PC: otra aplicación que lea el almacén ya no las ve en texto plano. Las que ya tenías se cifran solas al abrir osat, sin pedir nada. Si la carpeta de datos de osat pasa a otra PC, las credenciales quedan en la lista para volver a cargarlas (o pasalas con un `.osat`).
## [1.1.5-beta.1] - 2026-11-21

Versión beta: trae cambios que todavía se están probando.

### Agregado

- **Credenciales para los sitios web**: la llave de la barra de cualquier sitio abre una franja con tus credenciales guardadas. Elegís una y copiás la cuenta (IAM, tenant, organización…), el usuario o la contraseña con un clic, sin tapar la página. Desde la misma franja se agregan, editan y borran. Se guardan en el almacén de credenciales del sistema, no en los archivos de osat; con osat bloqueado no se pueden ver.
- **La contraseña copiada se borra del portapapeles a los 30 segundos**, si todavía está ahí.
- **Exportar las credenciales de los sitios en el .osat**: *Incluir las credenciales de los sitios* es una opción aparte, desmarcada de entrada. Al importar, las que tienen una etiqueta que ya existe no se duplican.

### Corregido

- **La estrella de un sitio guardado** ya no lo muestra como "no guardado" después de iniciar sesión, cuando la página cambia de dirección.

## [1.1.4-beta.1] - 2026-11-19

Versión beta: trae cambios que todavía se están probando.

### Agregado

- **En Windows, el escritorio remoto se abre con el cliente de Escritorio remoto de Windows**, dentro de la pestaña: copiar y pegar archivos en los dos sentidos, Kerberos, audio y reconexión automática. Se puede volver al cliente propio de osat con *Ajustes → General → Usar el cliente RDP del sistema*. Para pasar archivos al servidor también se pueden soltar sobre el escritorio y pegarlos allá con Ctrl+V.
- **VPN WireGuard solo para osat**: pegá o importá el `.conf` en *Ajustes → VPN* y activala con el botón del escudo de la barra lateral (aparece cuando hay una configurada). Con la VPN activa, SSH, SFTP, escritorio remoto, VNC, MongoDB y las actualizaciones salen por ella; el resto del equipo no cambia. Si la VPN no conecta, esas conexiones fallan en vez de salir por fuera. Con el cliente de Windows, las conexiones por RD Gateway se conectan directo.
- **Conexiones a MongoDB** con el `mongosh` de este equipo, directo o por un salto SSH, y compartidas con Claude como las terminales.
- **Importar de MongoDB Compass** las conexiones guardadas en esta PC, con sus contraseñas.
- **Pegar en los exploradores lo copiado fuera de osat**: en *Este equipo* y en los SFTP, *Pegar* toma lo último que copiaste, en osat, en el Explorador o en un escritorio remoto (los archivos del servidor se traen recién al pegar). Nunca pisa nada: si el nombre ya está, queda como "x - copia".
- **Recursos del servidor** en las terminales SSH a Linux: una barra al pie con CPU, RAM, disco y red, que se pliega con un clic. Se apaga en *Ajustes → General*.

### Corregido

- **El escritorio remoto ya no traba osat** cuando la sesión se cierra porque entró otro usuario o se venció el tiempo.
- **Copiar y pegar texto con el escritorio remoto en los dos sentidos** también con el cliente propio de osat (antes se cortaba al cambiar de ventana).

### Seguridad

- **Android**: el puente con la app pide una clave que solo conoce la página de osat, y `/call` exige el origen propio.
- **Huellas de servidores SSH**: se acepta la clave solo si es la de la huella que viste.
- **Puente con Claude**: el filtro de solo lectura rechaza más formas de saltearlo (opciones abreviadas, comodines, consultas DNS, `ps` con entorno y `docker inspect`).
- **Actualizaciones**: solo por https y nunca a una versión anterior.
- **Archivos `.osat`**: la contraseña de al menos 8 caracteres también se controla al abrirlos.
- **Navegador integrado**: los sitios rechazan pedidos que vienen de otro origen.
- **El log** oculta también códigos de un solo uso, respuestas, credenciales, cookies y claves de API.

## [1.1.3-beta.2] - 2026-11-14

Versión beta: trae cambios que todavía se están probando.

### Agregado

- **Explorar la carpeta de una terminal de este equipo**: con clic derecho → Explorar esta carpeta, en la pestaña o en la barra lateral, se abre *Este equipo* en la carpeta donde está la terminal en ese momento (sigue los `cd`). Anda con PowerShell, cmd, Git Bash y WSL; en WSL, las carpetas de Linux se abren como `\\wsl.localhost\<distribución>\...`.

## [1.1.3-beta.1] - 2026-11-14

Versión beta: trae cambios que todavía se están probando.

### Agregado

- **Las terminales se pueden renombrar**, tanto las de este equipo como las de un servidor, para saber qué hay en cada una: con doble clic o F2 sobre la pestaña, o con clic derecho → Renombrar, en la pestaña o en la barra lateral. El nombre se ve en la pestaña y en la barra lateral, y se guarda con los espacios de trabajo. Si lo dejás vacío, vuelve el nombre original.

## [1.1.2] - 2026-11-13

### Corregido

- **En Linux, osat muestra su logo** en el menú de aplicaciones y en la barra de tareas, en vez de un ícono genérico. Si ya lo tenías instalado, volvé a correr `instalar.sh` de esta versión.

## [1.1.1] - 2026-11-13

### Cambiado

- **En Windows, osat se instala y se actualiza sin pedir permisos de administrador**: el instalador lo pone en tu carpeta de usuario (`%LOCALAPPDATA%\Programs\OSAT`) y las actualizaciones lo reemplazan ahí mismo, sin preguntar.

### Cómo pasar a esta versión en Windows

Si instalaste osat con el instalador (la 1.1.0 o una anterior, en Archivos de programa):

1. **Desinstalá la versión que tenés**: *Configuración → Aplicaciones → Aplicaciones instaladas → OSAT → Desinstalar*. Este paso pide permisos de administrador una última vez, porque esa versión se instaló con ellos.
2. **Instalá esta versión** con `osat-v1.1.1-windows-x64-setup.exe`. No pide permisos de administrador.

Tus servidores, ajustes y contraseñas no se pierden: están guardados aparte y osat los encuentra al abrir.

Si usás la versión portátil (`.zip`), no hace falta hacer nada: se actualiza sola.

## [1.1.1-beta.2] - 2026-11-13

Versión beta: trae cambios que todavía se están probando.

### Corregido

- **En Windows, osat reconoce su instalación**: al actualizarse corre el instalador, así *Aplicaciones instaladas* muestra la versión nueva.

## [1.1.1-beta.1] - 2026-11-13

Versión beta: trae cambios que todavía se están probando.

### Cambiado

- **En Windows, osat se instala y se actualiza sin pedir permisos de administrador**: el instalador lo pone en tu carpeta de usuario (`%LOCALAPPDATA%\Programs\OSAT`). Si lo tenías instalado en Archivos de programa, la próxima actualización pide permisos una última vez; la siguiente ya pasa a tu carpeta de usuario y desde ahí no los vuelve a pedir.

## [1.1.0] - 2026-11-13

### Agregado

- **Control de versiones en la pestaña Repositorio**, como el panel de git de VS Code: los archivos modificados, nuevos y borrados se marcan en el árbol; en el panel nuevo ves lo preparado y lo que cambió, hacés commit, pull y push, y cambiás o creás ramas. Funciona con el git del servidor, por la misma conexión SSH.
- **Ver los cambios de un archivo** antes de hacer commit, lado a lado o unificado.
- **Barra de estado del repositorio**: la rama, los commits sin pushear y por traer, y de dónde es el remoto (GitHub, GitLab, Bitbucket u otro).
- **Recibir versiones beta** (Ajustes → General): si lo activás, osat te ofrece también las betas, además de las versiones estables.

## [1.1.0-beta.1] - 2026-11-12

Versión beta: trae funciones nuevas que todavía se están probando.

### Agregado

- **Control de versiones en la pestaña Repositorio**, como el panel de git de VS Code: los archivos modificados, nuevos y borrados se marcan en el árbol; en el panel nuevo ves lo preparado y lo que cambió, hacés commit, pull y push, y cambiás o creás ramas. Funciona con el git del servidor, por la misma conexión SSH.
- **Ver los cambios de un archivo** antes de hacer commit, lado a lado o unificado.
- **Barra de estado del repositorio**: la rama, los commits sin pushear y por traer, y de dónde es el remoto (GitHub, GitLab, Bitbucket u otro).
- **Recibir versiones beta** (Ajustes → General): si lo activás, osat te ofrece también las betas como esta, además de las versiones estables.

## [1.0.0] - 2026-11-12

Primera versión estable de osat.

### Lo que reúne

- **Terminal SSH, archivos por SFTP y escritorio remoto (RDP y VNC)** en pestañas en mosaico, también a través de bastiones y de un RD Gateway.
- **Sitios web**: tus paneles de administración guardados al lado de tus servidores, con el login guardado.
- **Snippets, broadcast, reenvío de puertos y Kubernetes**, e importación desde PuTTY, WinSCP, mRemoteNG y OpenSSH.
- **Seguridad**: contraseñas en el almacén del sistema, bloqueo con contraseña o Windows Hello.
- **Se actualiza sola** y te muestra las novedades de cada versión, en español o en inglés.

### Cambiado

- Sitio web y README renovados.

## [0.5.3] - 2026-11-12

### Cambiado

- Versión de prueba del actualizador: no cambia nada en osat. Sirve para ver el aviso de versión nueva en pantalla completa y en tu idioma.

## [0.5.2] - 2026-11-12

### Cambiado

- El aviso de actualización y las **novedades** salen en el idioma en que usás osat (español o inglés).
- El aviso de actualización y su progreso ocupan toda la ventana de osat en lugar de una tarjeta flotante.

## [0.5.1] - 2026-11-12

### Cambiado

- Las **novedades** de una versión nueva se abren en una pestaña de osat, después de restaurar tus pestañas de la última vez, en lugar de en una ventana flotante.

## [0.5.0] - 2026-11-12

### Agregado

- **Actualizaciones automáticas**: al abrir, osat busca si hay una versión nueva. Si la hay, te muestra qué trae y, con *Actualizar ahora*, la descarga con una barra de progreso, se cierra y se vuelve a abrir ya actualizado. Las conexiones abiertas se cierran al reiniciar. En Windows, si osat está instalado en Archivos de programa, Windows pide permiso para instalar.
- En Ajustes → General, *Buscar actualizaciones al abrir osat* (activado de entrada) apaga la búsqueda automática, y el botón *Buscar actualizaciones* busca en el momento. osat solo consulta las versiones publicadas en GitHub: no manda ningún dato tuyo.
- **Novedades**: la primera vez que abrís una versión nueva, osat te muestra lo que cambió en una pestaña (como esta).

## [0.4.0] - 2026-11-11

### Agregado

- **Guardar como TXT…** en el menú de la pestaña de una terminal (y en el de la terminal, si el clic derecho abre un menú): guarda en un `.txt` todo lo que la terminal tiene en memoria, sin colores.
- **Android (beta)**: terminal SSH y SFTP en una interfaz de una pantalla a la vez. Por ahora se compila desde el código (ver `android/README.md`).
- **Credenciales por defecto**: en Ajustes → *Credenciales por defecto* se cargan un usuario, una contraseña (va al almacén de credenciales del sistema) y un dominio para RDP. Las usan las conexiones con *Usar credenciales por defecto* (casilla en el editor, o clic derecho en un grupo para marcar todas sus conexiones, con una llave en la barra lateral) y, si les falta, las que no tienen usuario o contraseña propios. Cambiar la contraseña ahí la cambia para todas. Al exportar un .osat, *Incluir las credenciales por defecto* (apagada de entrada) las agrega con su contraseña; al importar, se elige si reemplazan las de este osat.
- **Exportar snippets y sitios web en el .osat**: al exportar, *Incluir los snippets* e *Incluir los sitios web* (marcadas, con la cantidad) suman todos los snippets y sitios, y se puede exportar solo eso, sin conexiones. Al importar, el resumen dice cuántos trae el archivo y se importan aunque no se elija ninguna conexión (los que ya tenés no se duplican).
- **Paquete para Linux**: `build/linux/empaquetar.sh` arma `osat-linux.tar.gz` con el programa, el ícono y `instalar.sh`, que lo instala para el usuario (sin `sudo`) con su acceso en el menú de aplicaciones. Ver *Paquete para Linux* en `docs/desarrollo.md`.
- **Escritorio remoto VNC** en una pestaña, con noVNC: protocolo *VNC* en el editor de conexiones (host, puerto 5900 y contraseña, que va al almacén de credenciales del sistema). Se llega directo o *a través de* una conexión SSH (*Proxy Jump*); para pasar por el SSH del propio servidor, se elige su conexión SSH y se pone `localhost` como host. La imagen se escala a la pestaña, hay portapapeles de texto (solo en Windows, como en RDP), botón *Ctrl+Alt+Supr* y aviso con *Reconectar* si se corta. Solo soporta servidores sin autenticación o con contraseña VNC; con VeNCrypt/TLS, RealVNC o Apple la pestaña lo dice.
- Sección **Sitios** en la barra lateral, arriba de Workspaces: páginas de internet guardadas que se abren en una pestaña con el navegador nativo (WebView2 en Windows, WebKitGTK en Linux), con el login guardado entre reinicios. Se agregan con el **+** (nombre y dirección), se editan o quitan con clic derecho, se ordenan arrastrando y se filtran con la búsqueda. El globo de la sección, el **+** de la barra del sitio o `Ctrl+Shift+T` abren una pestaña de navegador vacía para escribir cualquier dirección. La sección se pliega y recuerda cómo quedó. En Ajustes → General, *Sitios web* la apaga (cierra los sitios abiertos) y la vuelve a prender sin reiniciar.
- Escritorio remoto a través de un **RD Gateway**: campo *RD Gateway* en la conexión RDP (por ejemplo `rds.empresa.com`, o `host:puerto`). Usa el mismo usuario, dominio y contraseña que el equipo, con NTLM (sin Kerberos). Si el gateway pide aprobar el ingreso en el celular, la pestaña lo avisa y espera hasta 90 segundos; hay una sola aprobación por conexión (dos la primera vez, si hay que aceptar el certificado del equipo). No se combina con Proxy Jump. El aviso de certificado dice cuándo es el del gateway, y si el gateway rechaza la contraseña se vuelve a pedir.
- Escritorio remoto: con el equipo se usa TLS 1.2 aunque ofrezca 1.3. Windows 11 cortaba la sesión con "internal error" antes de la autenticación cuando se negociaba TLS 1.3. El log registra qué lado corta una sesión, con qué error y cuántos datos pasaron.
- Importar de mRemoteNG trae el RD Gateway de cada conexión RDP (también el heredado de la carpeta). Si está en "detectar" o usa otras credenciales, se importa igual y avisa.
- **Bloqueo con contraseña**: en Ajustes → Seguridad se activa una contraseña que osat pide al abrirse y después de los minutos sin uso que se elijan (0 = nunca). Con osat bloqueado no se abre ninguna conexión (tampoco las de *Restaurar la sesión al abrir*) y las que ya estaban siguen andando por detrás. En Windows también se desbloquea con Windows Hello, si la PC lo tiene; su diálogo aparece recién cuando osat está al frente (si se bloqueó minimizado o detrás de otra aplicación, espera a que se vuelva a la ventana). Es una pantalla de bloqueo: no cifra las credenciales y, si te olvidás la contraseña, osat no abre.

### Cambiado

- El puente con Claude Code se configura en Ajustes → **Claude MCP**; ya no hay botón en la barra lateral.
- La barra del explorador SFTP es solo de íconos y, en un panel angosto, se acomoda en vez de cortarse.
- El panel de transferencias se colapsa solo a los 2 segundos cuando todo terminó bien.
- Las dependencias de Go ya no van copiadas en el repositorio (`vendor/`): se bajan al compilar.

## [0.3.0] - 2026-10-31

### Agregado

- Pestaña **Snippets** para editarlos con más lugar: todos los snippets a la izquierda (con búsqueda y carpetas) y el elegido a la derecha, para editarlo, duplicarlo o borrarlo. Se abre con clic derecho en el botón de snippets de la barra lateral o con el lápiz del panel de snippets de la terminal.
- Barra lateral: botón de snippets junto al de Claude, que abre los snippets en la terminal activa (lo mismo que `Ctrl+Shift+S`).
- Este equipo: botón Adelante, Alt+←/→ y botones laterales del mouse, y al subir de carpeta queda seleccionada aquella de la que se venía (como en el SFTP).
- Ajustes: al pie, "Abrir carpeta de logs" y "Copiar información de diagnóstico" (antes estaban en Acerca de).
- Terminal: ajustes nuevos en Ajustes → Terminal. Texto: interlineado, espaciado entre letras, grosor de la letra y de la negrita, margen interno, contraste mínimo, negrita en colores brillantes y cursor sin foco. Comportamiento: confirmar antes de pegar varias líneas, líneas por paso de la rueda, volver al final al escribir o con salida nueva, separadores de palabra del doble clic y abrir links con clic o Ctrl+clic. Conexión: keepalive, tipo de terminal (TERM) y guardar lo que muestra cada terminal en un archivo. Los valores por defecto son los de antes.
- Terminal: al copiar al seleccionar aparece el aviso "Copiado".
- SFTP: botón Adelante junto a Atrás; los dos responden a Alt+←/→ y a los botones laterales del mouse. Al subir de carpeta queda seleccionada aquella de la que se venía.
- Terminal: lo que se selecciona con el mouse se copia solo al portapapeles, como en PuTTY. Viene encendido y se apaga en Ajustes → Terminal.
- Temas de color para toda la app y la terminal: Dracula, One Dark, Solarized oscuro y claro, Gruvbox oscuro, Nord, Tokyo Night, Catppuccin Mocha y Latte, Monokai, GitHub Dark y Light, Rosé Pine y Rosé Pine Dawn, Kanagawa y Everforest. Se eligen en Ajustes → Apariencia con tarjetas que muestran cada tema; con las flechas se pasa de uno a otro y se aplica al momento. La terminal en "Auto" usa la paleta del mismo tema. El logo mantiene siempre los colores de osat.
- Idioma: en Ajustes → General, **Idioma** con *Español*, *English* o *Igual que el sistema* (por defecto). Por ahora están traducidos al inglés la barra lateral (con Favoritos, carpetas fijadas y workspaces), las pestañas, la barra de título, el formulario de conexión, importar y exportar, Ajustes, "Acerca de", la terminal (con su reconexión, la búsqueda, los snippets y el broadcast), el reenvío de puertos, SFTP y el explorador de esta PC (lista de archivos, menús, transferencias, sincronización, búsqueda y sudo), el editor, el repositorio, el navegador integrado, el escritorio remoto, el puente con Claude Code, los diálogos generales el formato de las fechas y los mensajes de error de conexión, huellas, sudo y conflictos de archivos (se reconocen por su código, no por el texto) y los errores y avisos de las conexiones, archivos, reenvíos, búsqueda y sincronización que arma Go, los diálogos nativos de abrir y guardar, las páginas de error del navegador integrado y los errores de validación de conexiones, grupos, snippets, workspaces, importación y archivos `.osat`. Con eso, la interfaz queda traducida por completo; el resto se va traduciendo en las próximas versiones.
- Tema claro: en Ajustes → General, **Apariencia** con *Oscuro* (por defecto), *Claro* o *Igual que el sistema* (cambia solo si cambia el modo del sistema). Cambia toda la interfaz, incluido el resaltado del editor y la pantalla de carga, al instante y sin reiniciar. El color de fondo de la ventana al abrir también sigue el tema elegido.
- Temas de la terminal: en Ajustes → Terminal, **Colores** con osat oscuro (el de siempre), osat claro, Solarized oscuro y claro, Dracula, One Dark y Gruvbox oscuro, o *Igual que la interfaz* (por defecto). Se aplica al instante a todas las terminales abiertas, también al fondo que las rodea.
- Favoritos: *Agregar a favoritos* en el menú de una conexión y una sección **Favoritos** al principio de la lista, plegable, con acceso directo a esas conexiones. Se ordenan arrastrando (también desde un grupo para agregarlas) y la búsqueda las filtra. No viajan en los `.osat`.
- Carpetas fijadas del servidor: la chincheta de la pestaña SFTP o "Fijar carpeta" en el menú del explorador las deja bajo su servidor en la barra lateral, con su nombre opcional. Un clic abre el SFTP en esa carpeta. Se guardan en la conexión y viajan en los `.osat`.
- Log de osat en `logs/osat.log`, dentro de la carpeta de datos: arranque y cierre, conexiones y saltos (con el error exacto si falla), huellas de host, transferencias, reenvíos de puertos, escritorio remoto, puente con Claude, errores del frontend y cierres inesperados con su traza. Rota a los 5 MB (hasta 3 archivos viejos) y nunca guarda contraseñas, frases de claves ni tokens. También registra errores del almacén de credenciales que antes se perdían.
- Pantalla de ajustes (engranaje en la barra lateral o `Ctrl+,`; `Cmd+,` en macOS) con la fuente, el tamaño de letra, las líneas de historial y el cursor de la terminal. Los cambios se guardan al momento en `settings.json` y se aplican a las terminales abiertas sin reiniciar; el zoom de cada terminal sigue siendo solo de esa terminal. Incluye "Restaurar valores por defecto".
- Ajustes de la terminal: clic derecho con la opción "Abrir menú" (Copiar, Pegar, Seleccionar todo, Buscar y Limpiar pantalla) y campana visual (parpadea el borde) o con sonido.
- Ajustes de archivos: "Preguntar dónde descargar" (apagado, las descargas van directo a la carpeta de descargas, que se elige con "Elegir…") y qué hacer si el archivo ya existe en el destino (preguntar, reemplazar u omitir), para subidas, descargas y arrastres.
- Ajuste "Registro detallado" para sumar más detalle al log.
- En *Acerca de*: botones **Abrir carpeta de logs** y **Copiar información de diagnóstico** (versión, sistema, carpeta de datos y las últimas 200 líneas del log).
- Buscar en la terminal con `Ctrl+Shift+F`: resalta todas las coincidencias del historial, con contador, siguiente/anterior y opciones de mayúsculas, palabra completa y expresión regular.
- Certificados de usuario SSH: con autenticación por clave, si junto a la clave está el `-cert.pub` (por ejemplo `id_ed25519-cert.pub`; para una `.ppk`, `server.ppk-cert.pub` o `server-cert.pub`), osat se autentica con el certificado, igual que `ssh`. Un `-cert.pub` dañado o que no corresponde a la clave da un error que nombra el archivo.
- Comando inicial y variables de entorno en las conexiones SSH (*Opciones avanzadas*): el comando se escribe en el shell de cada terminal nueva, al duplicar y al reconectar, y las variables se mandan al abrirla. Si el servidor rechaza una variable (por `AcceptEnv`), la terminal abre igual y lo avisa en gris.
- Reenvío del agente SSH (conexiones SSH, *Opciones avanzadas*, desactivado por defecto): el servidor puede usar las claves del agente de esta PC (Pageant u OpenSSH agent) sin que salgan de la PC. Solo se reenvía al servidor final, nunca a los saltos. Al importar de OpenSSH, `ForwardAgent yes` lo activa. Si no hay agente en esta PC, la terminal abre igual y lo avisa en gris.
- Reenvío de puertos remoto (el `-R` de ssh): en el diálogo de reenvíos, el tipo *Remoto* abre un puerto del servidor (por defecto solo en su `localhost`) que llega a un puerto de esta PC. Se ve en la pestaña *Puertos* con su estado y tráfico. Si el servidor no permite abrir el puerto, el reenvío queda en error con las causas posibles.
- Reenvío de puertos dinámico (el `-D` de ssh): en el diálogo de reenvíos, el tipo *Dinámico (SOCKS)* abre un proxy SOCKS5 en `localhost` (solo el puerto de tu PC) que manda cada conexión por el servidor hacia el destino que pida el programa; los nombres los resuelve el servidor. Se ve en la pestaña *Puertos* como `SOCKS localhost:PUERTO`, con un botón para copiar `socks5h://localhost:PUERTO` y una explicación de uso. Soporta solo `CONNECT` (sin SOCKS4, `BIND` ni UDP).
- Sincronizar una carpeta del servidor con una de esta PC desde el explorador SFTP (*Sincronizar…*), como en WinSCP: subir, bajar o ambas; modo sincronizar o espejo; comparar por fecha y tamaño, solo tamaño o contenido (`sha256sum`); borrar en el destino (opcional) y exclusiones. Muestra una vista previa con casillas antes de copiar nada, corre como una transferencia del panel y deja en cada copia la fecha del original.
- Buscar archivos en el servidor desde el explorador SFTP (*Buscar…* o `Ctrl+F`): por nombre con comodines y, opcionalmente, por el texto que contienen, dentro de la carpeta actual y sus subcarpetas. Los resultados aparecen a medida que llegan (hasta 1.000), con *Detener*; sin `find` en el servidor se recorren las carpetas por SFTP.
- Reintentar transferencias falladas desde el panel. Si una subida o descarga de un archivo de más de 1 MB se corta por la conexión, se conserva lo ya transferido y *Reintentar* sigue desde ahí cuando es seguro (si no, empieza de cero y lo avisa en la fila).
- Reconexión automática de las terminales SSH y los exploradores SFTP cuando se cae la conexión: reintenta solo cada 1, 2, 4, 8, 16 y después 30 segundos (`Enter`: reintentar ya, `Esc`: cancelar; en el explorador, con botones), y enseguida si vuelve la red. La terminal conserva lo que había en pantalla y marca "── reconectado ──"; el explorador vuelve a la carpeta en la que estaba. Si hace falta una contraseña, un código o confirmar una huella, no reintenta y queda el "Presioná Enter" de siempre.
- Snippets (comandos guardados): `Ctrl+Shift+S` o *Snippets…* en el menú de la pestaña abre un panel en la terminal con buscador y carpetas, y cada snippet se pega (sin Enter) o se ejecuta (con Enter); se crean, editan, duplican y borran desde el panel. El comando puede tener varias líneas y variables `{{nombre}}` que osat pide al usarlo. Son globales (en todas las terminales, también las de esta PC) o de un grupo de conexiones (en las de ese grupo y sus subgrupos, y siguen al grupo cuando lo renombrás o movés; se borran con él). Se guardan en `snippets.json` y el archivo `.osat` los lleva (los globales siempre, y los de un grupo si exportás una conexión de ese grupo o de un subgrupo); al importar no se duplican y el diálogo de importación avisa cuántos trae.
- Broadcast a varias terminales: `Ctrl+Shift+M` o *Broadcast…* en el menú de la pestaña abre un diálogo para elegir las terminales abiertas y conectadas (vienen marcadas las que se ven en el mosaico); con dos o más, lo que se escribe o se pega en una va a todas. Las que reciben tienen un borde de color fuerte y una barra arriba dice "Escribiendo en N terminales" con *Detener* (`Ctrl+Shift+M` también lo detiene). Una terminal que se cierra o se cae sale sola, y con menos de dos se detiene. El panel de snippets suma *Ejecutar en las N terminales* mientras el broadcast está activo.
- Espacios de trabajo: con *Restaurar la sesión al abrir osat* (Ajustes → General, activado por defecto) vuelven al abrir osat las pestañas, los paneles del mosaico y sus proporciones de la última vez. La sección **Workspaces** de la barra lateral guarda el espacio actual con un nombre; un clic lo abre (reemplaza las pestañas abiertas, con confirmación) y con clic derecho se renombra, actualiza o borra. Cada pestaña restaurada se conecta recién cuando se muestra, y las de un mismo servidor comparten la conexión (una sola contraseña). No vuelven las pestañas de conexiones borradas ni los editores con cambios sin guardar, y se avisa cuáles. Se guardan en `workspaces.json`, sin contraseñas ni el contenido de las terminales; si el archivo está dañado se aparta como `workspaces.json.bak` y osat arranca igual.
- Editar archivos del servidor como root con sudo: osat lo ofrece cuando abrir o guardar falla por permiso denegado, y está *Abrir como root (sudo)* en el menú de un archivo. La pestaña lleva la marca **root** y la contraseña de sudo se recuerda solo en memoria mientras la conexión esté abierta.

### Cambiado

- Terminal: al salir de la shell (`exit`, `logout`, Ctrl+D) se cierra la pestaña. Si se corta la conexión, la pestaña queda y se reconecta como siempre.
- Barra lateral: un divisor debajo de "Este equipo" y otro debajo de Favoritos, como el de Workspaces.
- Ajustes: las categorías (Apariencia, Terminal, Archivos, General) se despliegan y se pliegan, se recuerda cuáles quedaron abiertas y la pestaña ocupa todo el ancho. Los colores de la terminal se eligen con las mismas tarjetas que la apariencia, con una vista previa de la terminal al costado.
- La barra lateral recuerda su ancho al volver a abrir osat.
- Las barras de scroll son finas (3px) y redondeadas, sin riel ni flechas.
- Ajustes, importar conexiones, nueva o editar conexión y Claude Code se abren como pestañas, igual que las de terminal o SFTP, en lugar de diálogos flotantes.
- El "Acerca de" ya no tiene los botones "Abrir carpeta de logs" y "Copiar información de diagnóstico".
- Los grupos de la barra lateral arrancan plegados: osat recuerda los que abriste o plegaste, y un grupo nuevo (o todos, la primera vez con esta versión) aparece plegado. Al buscar se abren para mostrar las coincidencias.
- Los títulos de las pestañas "Este equipo", "Puertos · …" y "Navegador" se arman al mostrarlos; los espacios de trabajo guardados antes siguen abriéndose igual. La pestaña de puertos y el explorador SFTP reconocen la conexión cortada por un código y ya no por el texto del error.
- Teclado: la barra lateral (Favoritos y grupos, "Este equipo", Workspaces) se recorre con las flechas (derecha e izquierda abren y pliegan grupos) con una sola parada de Tab por sección; los botones que aparecen al pasar el mouse salen del orden de Tab y sus acciones se alcanzan con la tecla Menú o `Shift+F10` sobre la fila o la pestaña; las pestañas se recorren con flechas, Inicio y Fin; los menús contextuales se recorren con flechas, Inicio, Fin, Enter y Esc, y devuelven el foco; los diálogos mantienen el foco adentro y lo devuelven al cerrarse.
- Accesibilidad: los botones de solo ícono tienen nombre para los lectores de pantalla, los diálogos se anuncian como diálogos modales con su título, y los divisores (barra lateral, paneles, explorador, repositorio) se enfocan con Tab y se mueven con las flechas. Las filas del explorador de archivos y las pestañas se pueden enfocar con Tab (Enter abre o activa; Espacio selecciona).
- Contraste de los textos (WCAG AA) en los dos temas: el gris más tenue (`--text-3`) es un poco más claro en el oscuro y más oscuro en el claro, el aviso ámbar del tema claro es más oscuro, y el texto de los ítems peligrosos del menú pasa a tinta sobre el rojo del tema oscuro.

- La terminal local por defecto es ahora un ajuste fijo: abrir otra terminal ya no cambia la que usa "Abrir terminal aquí". La primera vez se toma la que venías usando.
- En el diálogo de reenvíos, el tipo *Puerto del servidor* ahora se llama *Local*.

### Corregido

- Barra lateral: el encabezado de Favoritos no plegaba ni desplegaba la sección.

## [0.2.0] - 2026-10-30

### Agregado

- Terminal: lo que se selecciona con el mouse se copia solo al portapapeles, como en PuTTY. Viene encendido y se apaga en Ajustes → Terminal.
- Temas de color para toda la app (Ajustes → General → Apariencia): Dracula, Solarized oscuro y claro, Gruvbox oscuro y One Dark. La terminal en "Auto" usa la paleta del mismo tema.
- Jump host / ProxyJump: campo *Proxy Jump* en las conexiones SSH y RDP que apunta a otra conexión guardada. Terminal, SFTP, reenvío de puertos y escritorio remoto pasan por el salto, se pueden encadenar y cada uno verifica su propia huella.
- Importar `Host` de OpenSSH (`~/.ssh/config` o un archivo `config`) desde *Importar configuración*, con `Include`, comodines y `Host *`. Un `ProxyJump` se enlaza con la conexión del bastión.

## [0.1.0]

Primera versión.

### Agregado

- Terminal: lo que se selecciona con el mouse se copia solo al portapapeles, como en PuTTY. Viene encendido y se apaga en Ajustes → Terminal.
- Temas de color para toda la app (Ajustes → General → Apariencia): Dracula, Solarized oscuro y claro, Gruvbox oscuro y One Dark. La terminal en "Auto" usa la paleta del mismo tema.
- Gestor de conexiones con grupos anidados, búsqueda y colores, e importación de sesiones de PuTTY, WinSCP y mRemoteNG.
- Credenciales en el keyring del sistema, autenticación con contraseña, clave (OpenSSH y `.ppk`) o agente SSH, y verificación de host keys con `known_hosts` propio.
- Terminal SSH en pestañas (xterm.js), terminales de esta PC y duplicar pestaña.
- Explorador SFTP con subida y descarga de archivos y carpetas, arrastrar y soltar, editor rápido, comprimir y extraer en el servidor, vista previa de imágenes y apertura de carpetas como repositorio.
- Panel "Este equipo" con los archivos locales, carpetas fijadas y papelera.
- Reenvío de puertos locales (con atajos y Kubernetes por `kubectl` del servidor) y navegador integrado.
- Paneles en mosaico y escritorio remoto (RDP) dentro de una pestaña.
- Puente con Claude Code: servidor MCP local para compartir terminales.
