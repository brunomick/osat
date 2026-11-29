package i18n

// Textos de internal/updater y app_update.go (actualizaciones).
func init() {
	for k, v := range map[string]entry{
		"update.noRelease":      {es: "no hay una versión publicada", en: "there is no published version"},
		"update.httpStatus":     {es: "GitHub respondió %s", en: "GitHub answered %s"},
		"update.downloadStatus": {es: "la descarga respondió %s", en: "the download answered %s"},
		"update.incomplete":     {es: "descarga incompleta (%d de %d bytes)", en: "incomplete download (%d of %d bytes)"},
		"update.noAsset":        {es: "la versión %s no trae el archivo para este sistema", en: "version %s has no file for this system"},
		"update.missingInFile":  {es: "el archivo descargado no trae %s", en: "the downloaded file doesn't contain %s"},
		"update.insecureURL":    {es: "la actualización pide una dirección que no es https: %s", en: "the update asks for an address that is not https: %s"},
		"update.badPath":        {es: "ruta inválida en el archivo descargado: %s", en: "invalid path in the downloaded file: %s"},
		"update.notWritable": {
			es: "osat no puede reemplazarse a sí mismo en la carpeta donde está instalado: bajá la versión nueva de la página de descargas.",
			en: "osat can't replace itself in the folder where it's installed: download the new version from the downloads page.",
		},
		"update.systemPackage": {
			es: "osat se instaló con un paquete del sistema: la versión nueva llega con las actualizaciones del sistema (o con sudo apt upgrade, sudo dnf upgrade o sudo zypper update).",
			en: "osat was installed with a system package: the new version comes with your system updates (or with sudo apt upgrade, sudo dnf upgrade or sudo zypper update).",
		},
		"update.systemPackageBeta": {
			es: "Las betas no llegan por las actualizaciones del sistema: bajá el .deb o el .rpm de la página de descargas.",
			en: "Betas don't come with your system updates: download the .deb or .rpm from the downloads page.",
		},
		"update.flatpak": {
			es: "osat se instaló desde Flathub: la versión nueva llega con las actualizaciones de la tienda de software (o con flatpak update).",
			en: "osat was installed from Flathub: the new version comes with your software store's updates (or with flatpak update).",
		},
		"update.flatpakBeta": {
			es: "Las betas no llegan por Flathub: para probarlas, instalá el .deb, el .rpm o el .tar.gz de la página de descargas.",
			en: "Betas don't come through Flathub: to try them, install the .deb, .rpm or .tar.gz from the downloads page.",
		},
		"update.unsigned": {
			es: "la versión %s no trae la firma de osat (%s), así que no se instala: bajala de la página de descargas.",
			en: "version %s doesn't come with osat's signature (%s), so it won't be installed: download it from the downloads page.",
		},
		"update.badSignature": {
			es: "la firma de la versión %s no es válida: el archivo pudo haber sido cambiado, así que no se instala.",
			en: "the signature of version %s isn't valid: the file may have been tampered with, so it won't be installed.",
		},
		"update.notInSums": {es: "la lista firmada de la versión %s no incluye %s", en: "the signed list of version %s doesn't include %s"},
		"update.badHash": {
			es: "%s no coincide con lo que firmó osat: la descarga pudo haber sido cambiada, así que no se instala.",
			en: "%s doesn't match what osat signed: the download may have been tampered with, so it won't be installed.",
		},
		"update.notApp":      {es: "osat no está corriendo desde osat.app", en: "osat isn't running from osat.app"},
		"update.notHere":     {es: "en este sistema osat no se actualiza solo: bajá la versión nueva de la página de descargas.", en: "on this system osat doesn't update itself: download the new version from the downloads page."},
		"update.nothingToDo": {es: "no hay una actualización para instalar", en: "there is no update to install"},
	} {
		catalog[k] = v
	}
}
