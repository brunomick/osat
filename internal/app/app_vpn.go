package app

import (
	"encoding/base64"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"osat/internal/i18n"
	"osat/internal/store"
	"osat/internal/vpn"
)

// VpnInfo es lo que ve el frontend de las VPN: la configuración de cada una (sin secretos), cuál
// está activada y cómo está el túnel. Se usa una sola por vez.
type VpnInfo struct {
	WireGuard VpnConf    `json:"wireguard"`
	OpenVPN   VpnConf    `json:"openvpn"`
	Active    string     `json:"active"` // vpn.KindWireGuard, vpn.KindOpenVPN o "" si no hay ninguna activada
	Status    vpn.Status `json:"status"`
}

// VpnConf es una VPN guardada.
type VpnConf struct {
	Configured bool `json:"configured"`
	// El .conf sin la clave privada (WireGuard) o el .ovpn con los bloques de secretos vacíos (OpenVPN).
	Conf string `json:"conf"`
	// OpenVPN: pide usuario y contraseña (auth-user-pass). La contraseña está guardada y no vuelve.
	NeedsAuth bool   `json:"needsAuth,omitempty"`
	Username  string `json:"username,omitempty"`
}

// ovpnPassword es la contraseña de auth-user-pass entre los secretos de OpenVPN guardados (los
// demás van por el nombre del bloque: key, tls-auth…).
const ovpnPassword = "password"

// vpnMu ordena lo que cambia las VPN guardadas y el túnel (el arranque, activar, guardar, borrar):
// una operación no pisa a otra a mitad de camino (p. ej. el arranque no vuelve a levantar una VPN
// que se desactivó mientras la cargaba).
var vpnMu sync.Mutex

func (a *App) vpnInfo() VpnInfo {
	wg, ov := a.store.VPN(), a.store.OpenVPN()
	info := VpnInfo{
		WireGuard: VpnConf{Configured: wg.Conf != "", Conf: wg.Conf},
		OpenVPN:   VpnConf{Configured: ov.Conf != "", Conf: ov.Conf, NeedsAuth: vpn.OpenVPNNeedsAuth(ov.Conf), Username: ov.Username},
		Status:    vpn.Current(),
	}
	switch {
	case wg.Enabled:
		info.Active = vpn.KindWireGuard
	case ov.Enabled:
		info.Active = vpn.KindOpenVPN
	}
	if info.Active != "" && info.Status.State == vpn.StateOff {
		// al abrir osat, antes de que vpnAutoStart la levante
		info.Status.State, info.Status.Kind = vpn.StateConnecting, info.Active
	}
	return info
}

// vpnConfig arma la configuración de WireGuard guardada (con la clave del keyring).
func (a *App) vpnConfig() (vpn.Config, error) {
	v := a.store.VPN()
	if v.Conf == "" {
		return vpn.Config{}, i18n.Err("vpn.notConfigured")
	}
	return vpn.Parse(vpn.WithPrivateKey(v.Conf, a.store.VPNKey()))
}

// openVPNConfig arma la configuración de OpenVPN guardada (con los secretos).
func (a *App) openVPNConfig() (vpn.OpenVPNConfig, error) {
	v := a.store.OpenVPN()
	if v.Conf == "" {
		return vpn.OpenVPNConfig{}, i18n.Err("vpn.ovpnNotConfigured")
	}
	sec, err := a.store.OpenVPNSecrets()
	if err != nil {
		return vpn.OpenVPNConfig{}, err
	}
	return vpn.ParseOpenVPN(vpn.FillOpenVPNSecrets(v.Conf, sec), v.Username, sec[ovpnPassword])
}

// vpnAutoStart vuelve a activar la VPN al abrir osat si quedó activada.
func (a *App) vpnAutoStart() {
	vpnMu.Lock()
	defer vpnMu.Unlock()
	switch {
	case a.store.VPN().Enabled:
		cfg, err := a.vpnConfig()
		if err != nil {
			slog.Warn("no se pudo leer la VPN guardada", "kind", vpn.KindWireGuard, "err", err)
			vpn.Fail(vpn.KindWireGuard, err) // queda activada y en error: nada sale por fuera de la VPN
			return
		}
		vpn.Start(cfg)
	case a.store.OpenVPN().Enabled:
		cfg, err := a.openVPNConfig()
		if err != nil {
			slog.Warn("no se pudo leer la VPN guardada", "kind", vpn.KindOpenVPN, "err", err)
			vpn.Fail(vpn.KindOpenVPN, err)
			return
		}
		vpn.StartOpenVPN(cfg)
	}
}

// VpnGet devuelve las VPN guardadas y su estado.
func (a *App) VpnGet() VpnInfo { return a.vpnInfo() }

// VpnStatus devuelve solo el estado del túnel (para refrescar el botón).
func (a *App) VpnStatus() vpn.Status { return vpn.Current() }

// VpnSave guarda el .conf de WireGuard. Si no trae PrivateKey (se editó el texto que muestra
// osat, que no la incluye) se conserva la clave guardada. Si la VPN estaba activada, se reinicia
// con la configuración nueva.
func (a *App) VpnSave(conf string) (VpnInfo, error) {
	vpnMu.Lock()
	defer vpnMu.Unlock()
	conf = strings.TrimSpace(strings.ReplaceAll(conf, "\r\n", "\n"))
	key := vpn.PrivateKeyText(conf)
	full := conf
	if key == "" {
		full = vpn.WithPrivateKey(conf, a.store.VPNKey())
	}
	cfg, err := vpn.Parse(full)
	if err != nil {
		return a.vpnInfo(), err
	}
	enabled := a.store.VPN().Enabled
	if err := a.store.SaveVPN(store.VPN{Conf: vpn.StripPrivateKey(conf), Enabled: enabled}, key); err != nil {
		return a.vpnInfo(), i18n.Err("vpn.saveFailed", err)
	}
	slog.Info("VPN guardada", "kind", vpn.KindWireGuard, "server", cfg.Peers[0].Endpoint)
	if enabled {
		vpn.Start(cfg)
	}
	return a.vpnInfo(), nil
}

// VpnDelete borra la VPN WireGuard guardada (y la desactiva, si era la activada).
func (a *App) VpnDelete() (VpnInfo, error) {
	vpnMu.Lock()
	defer vpnMu.Unlock()
	if a.store.VPN().Enabled {
		vpn.Stop()
	}
	if err := a.store.DeleteVPN(); err != nil {
		return a.vpnInfo(), err
	}
	slog.Info("VPN borrada", "kind", vpn.KindWireGuard)
	return a.vpnInfo(), nil
}

// OpenVpnSave guarda el .ovpn. files son los archivos que se importaron con él (nombre →
// contenido): los que el .ovpn nombra (ca ca.crt, tls-auth ta.key…) quedan adentro. Los bloques de
// secretos que vienen vacíos (el texto que muestra osat) conservan lo guardado, y la contraseña
// vacía, la guardada si el servidor es el mismo. Si la VPN estaba activada, se reinicia con la
// configuración nueva.
func (a *App) OpenVpnSave(conf string, files map[string]string, username, password string) (VpnInfo, error) {
	vpnMu.Lock()
	defer vpnMu.Unlock()
	conf = strings.TrimSpace(strings.ReplaceAll(conf, "\r\n", "\n"))
	full, err := vpn.InlineOpenVPNFiles(conf, files)
	if err == nil {
		full, err = vpn.ExpandOpenVPNPKCS12(full)
	}
	if err != nil {
		return a.vpnInfo(), err
	}
	pub, secrets, inUser, inPass := vpn.SplitOpenVPNSecrets(full)
	old := a.store.OpenVPN()
	stored := map[string]string{}
	if old.Conf != "" {
		if s, err := a.store.OpenVPNSecrets(); err == nil {
			stored = s
		} // si no se pueden leer, los bloques vacíos dan error y hay que importar el .ovpn completo
	}
	keep := map[string]string{}
	for tag := range vpn.UsedOpenVPNSecrets(pub) {
		if v := secrets[tag]; v != "" {
			keep[tag] = v
		} else if v := stored[tag]; v != "" {
			keep[tag] = v
		}
	}
	// Las credenciales de un <auth-user-pass> del archivo pesan más que las de los campos.
	user, pass := strings.TrimSpace(username), password
	if inUser != "" || inPass != "" {
		user, pass = inUser, inPass
	}
	if pass == "" && sameOpenVPNServer(vpn.FillOpenVPNSecrets(old.Conf, stored), vpn.FillOpenVPNSecrets(pub, keep)) {
		pass = stored[ovpnPassword]
	}
	cfg, err := vpn.ParseOpenVPN(vpn.FillOpenVPNSecrets(pub, keep), user, pass)
	if err != nil {
		return a.vpnInfo(), err
	}
	if cfg.NeedsAuth {
		keep[ovpnPassword] = cfg.Password
	}
	v := store.OpenVPN{Conf: pub, Username: cfg.Username, Enabled: old.Enabled}
	if err := a.store.SaveOpenVPN(v, keep); err != nil {
		return a.vpnInfo(), i18n.Err("vpn.saveFailed", err)
	}
	slog.Info("VPN guardada", "kind", vpn.KindOpenVPN, "server", cfg.Remotes[0].String())
	if old.Enabled {
		vpn.StartOpenVPN(cfg)
	}
	return a.vpnInfo(), nil
}

// sameOpenVPNServer dice si los dos .ovpn (con sus secretos) van al mismo servidor: los mismos
// remote y la misma CA. La contraseña guardada solo se reusa así: la de un servidor no se le da a
// otro que trae un .ovpn nuevo.
func sameOpenVPNServer(a, b string) bool {
	ca, errA := vpn.ParseOpenVPN(a, "-", "-") // usuario y contraseña de relleno: solo se miran el servidor y la CA
	cb, errB := vpn.ParseOpenVPN(b, "-", "-")
	return errA == nil && errB == nil && slices.Equal(ca.Remotes, cb.Remotes) && ca.CA == cb.CA
}

// OpenVpnDelete borra la VPN OpenVPN guardada (y la desactiva, si era la activada). Si no se puede
// borrar, sigue como estaba (también el túnel).
func (a *App) OpenVpnDelete() (VpnInfo, error) {
	vpnMu.Lock()
	defer vpnMu.Unlock()
	wasActive := a.store.OpenVPN().Enabled
	if err := a.store.DeleteOpenVPN(); err != nil {
		return a.vpnInfo(), err
	}
	if wasActive {
		vpn.Stop()
	}
	slog.Info("VPN borrada", "kind", vpn.KindOpenVPN)
	return a.vpnInfo(), nil
}

// VpnSetActive activa la VPN kind (vpn.KindWireGuard o vpn.KindOpenVPN; la otra se apaga) o, con
// "", la desactiva, y lo recuerda para la próxima vez. Al activarla, el error (si el túnel no se
// pudo levantar) vuelve al frontend, pero la VPN queda activada: las conexiones fallan en vez de
// salir directo.
func (a *App) VpnSetActive(kind string) (VpnInfo, error) {
	vpnMu.Lock()
	defer vpnMu.Unlock()
	var start func() error
	switch kind {
	case "":
	case vpn.KindWireGuard:
		cfg, err := a.vpnConfig()
		if err != nil {
			return a.vpnInfo(), err
		}
		start = func() error { return vpn.Start(cfg) }
	case vpn.KindOpenVPN:
		cfg, err := a.openVPNConfig()
		if err != nil {
			return a.vpnInfo(), err
		}
		start = func() error { return vpn.StartOpenVPN(cfg) }
	default:
		return a.vpnInfo(), i18n.Err("vpn.unknownKind", kind)
	}
	if err := a.saveVpnSelection(kind); err != nil {
		return a.vpnInfo(), i18n.Err("vpn.saveFailed", err) // sigue la VPN de antes, guardada y andando
	}
	var err error
	if start != nil {
		err = start()
	} else {
		vpn.Stop()
	}
	return a.vpnInfo(), err
}

// saveVpnSelection guarda que la VPN activada es kind ("" ninguna) como una sola decisión: primero
// se activa la nueva y después se apaga la otra (nunca quedan las dos apagadas en el medio), y si
// algo falla se deshace lo que se guardó.
func (a *App) saveVpnSelection(kind string) error {
	wg, ov := a.store.VPN(), a.store.OpenVPN()
	type change struct {
		on   bool
		save func(on bool) error
	}
	var changes []change
	if wg.Conf != "" && wg.Enabled != (kind == vpn.KindWireGuard) {
		changes = append(changes, change{kind == vpn.KindWireGuard, func(on bool) error {
			v := wg
			v.Enabled = on
			return a.store.SaveVPN(v, "")
		}})
	}
	if ov.Conf != "" && ov.Enabled != (kind == vpn.KindOpenVPN) {
		changes = append(changes, change{kind == vpn.KindOpenVPN, func(on bool) error {
			v := ov
			v.Enabled = on
			return a.store.SaveOpenVPN(v, nil)
		}})
	}
	if len(changes) == 2 && !changes[0].on {
		changes[0], changes[1] = changes[1], changes[0] // la que se activa, primero
	}
	for i, c := range changes {
		if err := c.save(c.on); err != nil {
			for _, done := range changes[:i] {
				done.save(!done.on)
			}
			return err
		}
	}
	return nil
}

// vpnFileMax es el tamaño máximo de un archivo de VPN (configuración, certificado o clave).
const vpnFileMax = 1 << 20

// VpnPickFiles abre el selector de archivos del sistema para importar la configuración de la VPN kind
// (WireGuard: un .conf; OpenVPN: el .ovpn y los archivos que nombra) y devuelve los elegidos, nombre →
// contenido (vacío si se cancela). Es el selector de Go, como en el resto de osat: con el del navegador
// (<input type="file">), al volver a la ventana WebView2 fallaba al recuperar el foco y osat se cerraba.
func (a *App) VpnPickFiles(kind string) (map[string]string, error) {
	opts := runtime.OpenDialogOptions{Title: i18n.T("vpn.pickFiles")}
	all := runtime.FileFilter{DisplayName: i18n.T("native.allFiles"), Pattern: "*.*"}
	var paths []string
	switch kind {
	case vpn.KindWireGuard:
		opts.Filters = []runtime.FileFilter{{DisplayName: i18n.T("vpn.filterWireGuard"), Pattern: "*.conf"}, all}
		p, err := nativeOpenFileDialog(a.ctx, opts)
		if err != nil {
			return nil, err
		}
		if p != "" {
			paths = []string{p}
		}
	case vpn.KindOpenVPN:
		opts.Filters = []runtime.FileFilter{{DisplayName: i18n.T("vpn.filterOpenVPN"), Pattern: "*.ovpn;*.conf;*.crt;*.pem;*.key;*.p12;*.pfx;*.txt"}, all}
		p, err := nativeOpenMultipleFilesDialog(a.ctx, opts)
		if err != nil {
			return nil, err
		}
		paths = p
	default:
		return nil, i18n.Err("vpn.unknownKind", kind)
	}
	return readVpnFiles(paths)
}

// readVpnFiles lee los archivos elegidos (nombre sin la carpeta → contenido). Los binarios (el .p12 de
// OpenVPN) van en base64, como en el bloque <pkcs12> de un .ovpn. Dos con el mismo nombre (sin mirar
// mayúsculas) son un error: el .ovpn los nombra así.
func readVpnFiles(paths []string) (map[string]string, error) {
	out := map[string]string{}
	seen := map[string]bool{}
	for _, p := range paths {
		k := strings.ToLower(filepath.Base(p))
		if seen[k] {
			return nil, i18n.Err("vpn.ovpnDupFile", filepath.Base(p))
		}
		seen[k] = true
		b, err := readVpnFile(p)
		if err != nil {
			return nil, err
		}
		ext := strings.ToLower(filepath.Ext(p))
		if ext == ".p12" || ext == ".pfx" || !utf8.Valid(b) {
			out[filepath.Base(p)] = wrapBase64(b)
			continue
		}
		out[filepath.Base(p)] = string(b)
	}
	return out, nil
}

// readVpnFile lee el archivo, hasta vpnFileMax (contando lo que se lee, no lo que decía antes).
func readVpnFile(p string) ([]byte, error) {
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, vpnFileMax+1))
	if err != nil {
		return nil, err
	}
	if len(b) > vpnFileMax {
		return nil, i18n.Err("vpn.fileTooBig", filepath.Base(p))
	}
	return b, nil
}

// wrapBase64 es b en base64, en líneas de 64 caracteres.
func wrapBase64(b []byte) string {
	s := base64.StdEncoding.EncodeToString(b)
	var lines []string
	for len(s) > 64 {
		lines, s = append(lines, s[:64]), s[64:]
	}
	return strings.Join(append(lines, s), "\n")
}
