# Changelog

The important changes in osat, in English. Versions before 0.4.0 are only in the Spanish [CHANGELOG.md](CHANGELOG.md).

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/).

## [1.5.0-beta.2] - 2026-12-18

Beta version: it brings changes that are still being tested.

### Added

- **The AI can upload and download files** through the MCP bridge: `upload_file` uploads files or folders from your PC to the server of a shared SSH terminal and `download_file` brings them to your PC (to *Downloads* by default). They ask for permission like `run_command`, show up and can be canceled in the transfers panel, and never overwrite anything without asking you: if something already exists, the AI tells you and asks whether to replace or skip it. What the AI moves in one request has a limit you choose in *Settings → MCP bridge* (10 GB by default); your own transfers have no limit. For them to ask for permission, copy the permission rules (or the opencode or Codex block) again from *Settings → MCP bridge*: the ones you already had don't name them. Codex now waits up to 330 s per tool.

### Changed

- **Settings always opens with every category collapsed**: it no longer remembers which ones were left open last time.

## [1.5.0-beta.1] - 2026-12-18

Beta version: it brings changes that are still being tested.

### Added

- **OpenVPN VPN, alongside WireGuard**: in *Settings → VPN* you import the `.ovpn` together with the files it names (`ca.crt`, `client.crt`, `client.key`, `client.p12`, `ta.key`…) or a `.ovpn` with everything inside, and fill in the username and password if it asks for them. It works over UDP or TCP, with a client certificate (in PEM or in a `.p12` without a password) and/or username and password, and with `tls-auth`, `tls-crypt` or `tls-crypt-v2`. If the `.ovpn` has `verify-x509-name`, osat checks the server is that one before sending it the username and password. Like WireGuard, it's for osat only: it installs no drivers and doesn't touch the computer's network. Private keys and the password are stored encrypted. If the server stops answering or asks to renegotiate the keys, osat reconnects by itself (with the same IP, open connections carry on).
- **With both WireGuard and OpenVPN configured**, the shield in the sidebar asks which one to turn on in a menu; only one is used at a time. *Settings → VPN* picks the active one.

## [1.4.2] - 2026-12-03

It brings everything in the 1.4.0-beta.1 and 1.4.1-beta.1 betas (separate credentials and a default gateway for RDP, installing on Windows with one command, full screen with `F11`, the page icon in site tabs, "Replace key and connect" with OpenSSH's `known_hosts`, local destinations going out directly with the VPN) and also:

### Added

- **The MCP bridge works with opencode and Codex**, besides Claude Code: in *Settings → MCP bridge* you choose the client and osat shows you how to add it, with its token and the permission rules for the chosen mode (read-only tools run without asking and the rest ask for approval in the client): the Claude Code command, the block for `opencode.json` or the one for `~/.codex/config.toml`.

### Changed

- **The bridge no longer names Claude**: the section is called *MCP bridge* and the texts talk about the AI or your AI client. The share button on tabs becomes a terminal with a sparkle, next to the "x"; with the terminal shared, it fills with the theme color.

## [1.4.1-beta.1] - 2026-12-02

Beta version: it brings changes that are still being tested.

### Fixed

- **"Replace key and connect" no longer repeats the server key changed warning** when the old key was in the PC's OpenSSH `known_hosts` (`~/.ssh/known_hosts`, from having connected with `ssh` before): it now trusts the new key when you accept the change. The OpenSSH `known_hosts` is left untouched.
- **With the VPN on, local destinations go out directly** (`localhost`, `127.0.0.0/8`, `::1`): for example, mongosh to a `kubectl port-forward` on the PC. Private networks still go through the VPN.

## [1.4.0-beta.1] - 2026-12-01

Beta version: it brings changes that are still being tested.

### Added

- **Own credentials for the RD Gateway**: in an RDP connection, the gateway's user, domain and password can differ from the computer's (for example, your two-factor account for the gateway and an administrator for the server). Each one can use the default credentials. Without a gateway user, the computer's are used, as before. The form puts the computer credentials and the gateway in separate boxes. Importing from mRemoteNG brings the gateway's own credentials.
- **Default gateway**: in *Settings → Default credentials* you set an RD Gateway with its credentials, and each RDP connection picks *No gateway*, *Default gateway* or *Manual*. Changing it in *Settings* changes it in every connection that uses it.
- **Install on Windows with one command**: in PowerShell, `irm https://brunomick.github.io/osat/install.ps1 | iex`.
- **Full screen**: `F11` puts osat in full screen and another `F11` brings back the window (on macOS, `Ctrl+Cmd+F`). It also works with the focus on a remote desktop or a website.
- **Page icon on website tabs**: each tab shows the open page's icon instead of the globe, even if the site isn't saved.

### Fixed

- **Website credential filling skips decoy fields** that some pages hide off screen (like the Huawei Cloud IAM user login): it used to fill them and only got the account right.

### Removed

- **The Flatpak**: osat won't be on Flathub. On Linux it installs with the `.deb`, the `.rpm`, the one-command installer or the `.tar.gz`.

## [1.3.2] - 2026-11-29

### Fixed

- **mongosh in the Flatpak**: osat looks for it on your system (it used to say it wasn't installed), and the multi-line scripts Claude sends arrive fine.
- **Installed with the `.deb`, the `.rpm` or from Flathub, osat no longer announces a new version when it opens**: your system updates or the store tell you, once the version is there. *Check for updates* in *Settings* still says if there is one.

## [1.3.1] - 2026-11-29

### Added

- **osat as a Flatpak**, to reach Flathub and Linux software stores (GNOME Software, Discover). The terminal of this computer and the ProxyCommand open on your system, with your programs, and your connections are the same as with the `.deb` or `.rpm`. Updates come through the store.

## [1.3.0] - 2026-11-29

It brings everything in the 1.3.0-beta.1 beta (proxy and ProxyCommand, OpenSSH `known_hosts`, legacy algorithms, SSH key generation, permissions and image preview in the file browser, signed updates) and also:

### Added

- **.deb and .rpm packages for Linux**: on Ubuntu, Debian, Mint, Fedora, openSUSE and derivatives, osat installs with your system's package, or with a single command on any distribution: `curl -fsSL https://brunomick.github.io/osat/install.sh | sh`. The package brings everything it needs, WebKitGTK included, and adds osat's repository: new versions come with your system updates, and osat no longer offers to download them. The `.tar.gz` stays for other distributions.

## [1.3.0-beta.1] - 2026-11-29

Beta version: it brings changes that are still being tested.

### Added

- **Proxy and ProxyCommand** for SSH connections (*Advanced options*): the connection can go through a SOCKS5 or HTTP proxy (`socks5://host:port` or `http://host:port`) or be opened by a command on this PC, like OpenSSH's `ProxyCommand` (`%h`, `%p` and `%r` are the host, port and user). Importing from OpenSSH now brings the `ProxyCommand` along.
- **osat also uses OpenSSH's `known_hosts`** (`~/.ssh/known_hosts`) to verify servers: if you already trusted one with `ssh`, osat doesn't ask again, and if its key changed, it warns you. osat never writes to that file.
- **Allow old algorithms** (*Advanced options*): for switches, routers and old servers that only speak insecure algorithms, such as `diffie-hellman-group1-sha1` or `ssh-rsa` with SHA-1. With a modern server a secure one is still used. Importing from OpenSSH turns it on only if the Host asks for them.
- **Generate SSH keys**: *Generate…*, next to *Browse*, creates an ed25519 key in your `.ssh` folder, with an optional passphrase, and shows the public key so you can copy it to the server. It never overwrites an existing key.
- **Permissions in the file explorer**: read, write and execute checkboxes for owner, group and others, setuid, setgid and sticky, the octal number, and the owner and group. If the server doesn't let you change something, osat offers to do it as root.
- **Image preview**: double-clicking an image on the server (`.png`, `.jpg`, `.gif`, `.webp`, `.svg`…) shows it, with its size and dimensions, up to 20 MB.
- **Fill in with any credential**: in the sites' credentials panel, *Fill in* shows on all of them. The site's own ones are in color and the rest without color.

### Changed

- **The Claude bridge is off** on new installs: it opens no port until you turn it on in *Settings → Claude MCP*. If you already had it on, it stays on.
- **The Claude bridge's read-only commands** need the options after the subcommand (`kubectl get pods -n prod`, not `kubectl -n prod get pods`). In PowerShell and cmd they aren't accepted as read-only: Claude has to ask for your permission.
- **Sites are filled in automatically only over https** (or on this PC). On an http page the credentials panel opens and you decide.

### Security

- **Signed updates**: every version is published with a signature, and from this one on osat only installs updates with a valid signature. If someone changed a file of a published version, osat won't install it.
- **The Claude bridge's read-only filter**: it can no longer be bypassed by splitting names with quotes (`~/'.ss'h/id_''rsa`) or by putting an option with a value before the subcommand (`kubectl -n get delete …`), and more options that write or change something are blocked (`ss -D`, `dmesg -n`, `sysctl -f`, `tree -R`, the `e` of `ps`).
- **Before typing a command, the bridge erases whatever was left typed at the prompt**, so a command from Claude is never added to something half-typed.
- **SSH agent forwarding with confirmation**: every time the server wants to sign with your agent, osat asks (this time, until the connection closes, or deny). The server can no longer add, remove or lock keys in your agent.
- **Keys that come in an `.osat` are stored protected** on Windows, like the rest of the secrets: only your account on this PC can open them, even without a passphrase. The ones you already had are protected when osat opens.
- **Sites' credentials are no longer lost** if the key that encrypts them can't be opened for a moment: osat warns you instead of replacing it.
- **Updated dependencies**, among them the SSH one, with fixes for disconnections a server could cause.

### Fixed

- **On Windows, updating no longer recreates the desktop shortcut** if you had deleted it.

## [1.2.1] - 2026-11-27

### Added

- **Open folders you don't have permission for as root** in the file explorer. If the server won't let you into a folder, osat offers to open it with sudo, just like it already did when editing a file, and asks for the password if needed. Once you accept, other folders without permission in that tab open the same way without asking again. Requires GNU find on the server.

## [1.2.0] - 2026-11-26

### Changed

- Tidied up the whole mess.

### Added

- **Saved sites show their page's icon** in the sidebar, instead of the globe. osat takes it from the page when you open it or save it with the star, downloads it without cookies or third-party services, and renews it once a week.
## [1.1.6-beta.1] - 2026-11-26

Beta version: it brings changes that are still being tested.

### Added

- **Persistent shells**: SSH terminals that keep running on the server even if you close the tab, close osat or the network drops, with tmux underneath and without having to use it. Right-click a server → *New persistent shell…*, pick a name and that's it. Under the server, in the sidebar, you see all of the server's shells (yours, other osats' and tmux sessions made by hand), with how many people are inside; one click opens them again with the recent history and normal scrolling. You can rename them (it renames the tmux session, everyone sees the new name), end them, or open them *view only* (tmux 3.1 or newer). If someone is inside, osat warns you before going in. Workspaces and automatic reconnection go back to the same shell. Needs tmux 3.0 or newer on the server.
- **Fill in sites' logins with your credentials**: each credential now has a *domain* (when you create it from a site it comes with the page's). When you open the login of a site that has a single credential for its domain, osat types it in by itself, without submitting the form and without overwriting what you already typed. If there are several, the credentials panel opens so you can pick one with *Fill in*. The key in the bar shows a dot when there are credentials for the page. If you don't want it on a site, close the panel: in that tab it won't fill in or open by itself again.

### Changed

- **Site credentials are in a panel beside the page**, which shrinks without being covered, instead of the strip at the top. It shows all of them: the page's first, with account, user and password to copy. You add, edit and delete them from there.

### Security

- **Site credentials are stored encrypted** in the system credential store, with a key of this PC: another application that reads the store no longer sees them in plain text. The ones you already had are encrypted by themselves when osat opens, without asking anything. If osat's data folder moves to another PC, the credentials stay in the list so you can enter them again (or move them with a `.osat`).
## [1.1.5-beta.1] - 2026-11-21

Beta version: it brings changes that are still being tested.

### Added

- **Credentials for web sites**: the key in any site's bar opens a strip with your saved credentials. Pick one and copy the account (IAM, tenant, organization…), the user or the password with one click, without covering the page. You add, edit and delete them from the same strip. They're kept in the system credential store, not in osat's files; while osat is locked they can't be seen.
- **A copied password is cleared from the clipboard after 30 seconds**, if it's still there.
- **Export site credentials in the .osat**: *Include site credentials* is a separate option, unchecked by default. When importing, the ones whose label already exists aren't duplicated.

### Fixed

- **The star of a saved site** no longer shows it as "not saved" after you log in and the page changes its address.

## [1.1.4-beta.1] - 2026-11-19

Beta version: it brings changes that are still being tested.

### Added

- **On Windows, remote desktops open with the Windows Remote Desktop client**, inside the tab: copy and paste files both ways, Kerberos, audio and automatic reconnection. You can go back to osat's own client with *Settings → General → Use the system RDP client*. To send files to the server you can also drop them on the desktop and paste them there with Ctrl+V.
- **WireGuard VPN for osat only**: paste or import the `.conf` in *Settings → VPN* and turn it on with the shield button in the sidebar (it shows up once one is configured). With the VPN on, SSH, SFTP, remote desktop, VNC, MongoDB and updates go through it; the rest of the computer doesn't change. If the VPN doesn't connect, those connections fail instead of going outside it. With the Windows client, connections through an RD Gateway connect directly.
- **MongoDB connections** with this computer's `mongosh`, directly or through an SSH jump, and shared with Claude like terminals.
- **Import from MongoDB Compass** the connections saved on this PC, with their passwords.
- **Paste in the file explorers what you copied outside osat**: in *This computer* and in SFTP, *Paste* takes the last thing you copied, in osat, in Explorer or in a remote desktop (the server's files are fetched only when you paste). It never overwrites anything: if the name is taken, it becomes "x - copia".
- **Server resources** in SSH terminals to Linux: a bar at the bottom with CPU, RAM, disk and network, which folds away with a click. Turn it off in *Settings → General*.

### Fixed

- **The remote desktop no longer freezes osat** when the session closes because another user logged in or it timed out.
- **Copying and pasting text with the remote desktop works both ways** with osat's own client too (it used to stop after switching windows).

### Security

- **Android**: the bridge with the app asks for a key only osat's page knows, and `/call` requires its own origin.
- **SSH server fingerprints**: the key is accepted only if it matches the fingerprint you saw.
- **Claude bridge**: the read-only filter rejects more ways around it (abbreviated options, globs, DNS lookups, `ps` with environment and `docker inspect`).
- **Updates**: https only, and never to an older version.
- **`.osat` files**: the password of at least 8 characters is also checked when opening them.
- **Built-in browser**: sites reject requests coming from another origin.
- **The log** also hides one-time codes, answers, credentials, cookies and API keys.

## [1.1.3-beta.2] - 2026-11-14

Beta version: it brings changes that are still being tested.

### Added

- **Browse the folder of a terminal on this computer**: right-click → Browse this folder, on the tab or in the sidebar, opens *This computer* in the folder the terminal is in right now (it follows `cd`). It works with PowerShell, cmd, Git Bash and WSL; in WSL, Linux folders open as `\\wsl.localhost\<distribution>\...`.

## [1.1.3-beta.1] - 2026-11-14

Beta version: it brings changes that are still being tested.

### Added

- **Terminals can be renamed**, both the ones on this computer and the ones on a server, so you know what's in each one: double-click or press F2 on the tab, or right-click → Rename, on the tab or in the sidebar. The name shows on the tab and in the sidebar, and it's saved with workspaces. Leave it empty to get the original name back.

## [1.1.2] - 2026-11-13

### Fixed

- **On Linux, osat shows its logo** in the applications menu and the taskbar, instead of a generic icon. If you already had it installed, run this version's `instalar.sh` again.

## [1.1.1] - 2026-11-13

### Changed

- **On Windows, osat installs and updates without asking for administrator permissions**: the installer puts it in your user folder (`%LOCALAPPDATA%\Programs\OSAT`) and updates replace it right there, without asking.

### How to move to this version on Windows

If you installed osat with the installer (1.1.0 or earlier, in Program Files):

1. **Uninstall the version you have**: *Settings → Apps → Installed apps → OSAT → Uninstall*. This step asks for administrator permissions one last time, because that version was installed with them.
2. **Install this version** with `osat-v1.1.1-windows-x64-setup.exe`. It doesn't ask for administrator permissions.

Your servers, settings and passwords aren't lost: they're saved separately and osat finds them when it opens.

If you use the portable version (`.zip`), there's nothing to do: it updates itself.

## [1.1.1-beta.2] - 2026-11-13

Beta version: it brings changes that are still being tested.

### Fixed

- **On Windows, osat recognizes its installation**: when it updates it runs the installer, so *Installed apps* shows the new version.

## [1.1.1-beta.1] - 2026-11-13

Beta version: it brings changes that are still being tested.

### Changed

- **On Windows, osat installs and updates without asking for administrator permissions**: the installer puts it in your user folder (`%LOCALAPPDATA%\Programs\OSAT`). If you had it installed in Program Files, the next update asks for permissions one last time; the one after that moves to your user folder and from then on it doesn't ask again.

## [1.1.0] - 2026-11-13

### Added

- **Source control in the Repository tab**, like VS Code's git panel: modified, new and deleted files are marked in the tree; in the new panel you see what's staged and what changed, commit, pull and push, and switch or create branches. It works with the server's git, over the same SSH connection.
- **See a file's changes** before committing, side by side or unified.
- **Repository status bar**: the branch, the commits not pushed and to pull, and where the remote is (GitHub, GitLab, Bitbucket or other).
- **Get beta versions** (Settings → General): if you turn it on, osat also offers you betas, besides the stable versions.

## [1.1.0-beta.1] - 2026-11-12

Beta version: it brings new features that are still being tested.

### Added

- **Source control in the Repository tab**, like VS Code's git panel: modified, new and deleted files are marked in the tree; in the new panel you see what's staged and what changed, commit, pull and push, and switch or create branches. It works with the server's git, over the same SSH connection.
- **See a file's changes** before committing, side by side or unified.
- **Repository status bar**: the branch, the commits not pushed and to pull, and where the remote is (GitHub, GitLab, Bitbucket or other).
- **Get beta versions** (Settings → General): if you turn it on, osat also offers you betas like this one, besides the stable versions.

## [1.0.0] - 2026-11-12

The first stable version of osat.

### What it brings together

- **SSH terminal, SFTP files and remote desktop (RDP and VNC)** in tiled tabs, also through jump hosts and an RD Gateway.
- **Websites**: your admin panels saved next to your servers, with your login kept.
- **Snippets, broadcast, port forwarding and Kubernetes**, plus importing from PuTTY, WinSCP, mRemoteNG and OpenSSH.
- **Security**: passwords in the system keyring, a password lock or Windows Hello.
- **Updates itself** and shows you what's new in each version, in English or Spanish.

### Changed

- Refreshed website and README.

## [0.5.3] - 2026-11-12

### Changed

- A test release of the updater: nothing changes in osat. It's there to see the new-version notice full screen and in your language.

## [0.5.2] - 2026-11-12

### Changed

- The update notice and the **what's new** notes show up in the language you use osat in (English or Spanish).
- The update notice and its progress use the whole osat window instead of a floating card.

## [0.5.1] - 2026-11-12

### Changed

- The **what's new** notes of a new version open in an osat tab, after your tabs from last time are restored, instead of a floating window.

## [0.5.0] - 2026-11-12

### Added

- **Automatic updates**: when it opens, osat checks whether there's a new version. If there is, it shows you what's in it and, with *Update now*, downloads it with a progress bar, closes and opens again already updated. Open connections close when it restarts. On Windows, if osat is installed in Program Files, Windows asks for permission to install.
- In Settings → General, *Check for updates when osat opens* (on by default) turns the automatic check off, and the *Check for updates* button checks right away. osat only looks at the versions published on GitHub: it doesn't send any of your data.
- **What's new**: the first time you open a new version, osat shows you what changed in a tab (like this one).

## [0.4.0] - 2026-11-11

### Added

- **Save as TXT…** in a terminal tab's menu (and in the terminal's own menu, if right-click opens a menu): saves everything the terminal holds in memory to a `.txt` file, without colors.
- **Android (beta)**: SSH terminal and SFTP in a one-screen-at-a-time interface. For now it's built from source (see `android/README.md`).
- **Default credentials**: in Settings → *Default credentials* you set a username, a password (stored in the system's credential store) and an RDP domain. Connections with *Use default credentials* use them (a checkbox in the editor, or right-click a group to tick all its connections, marked with a key in the sidebar), and so do connections missing their own username or password. Changing the password there changes it for all of them. When exporting a .osat, *Include the default credentials* (off by default) adds them with their password; when importing, you choose whether they replace this osat's.
- **Export snippets and websites in the .osat**: when exporting, *Include the snippets* and *Include the websites* (ticked, with the count) add all snippets and sites, and you can export only those, without connections. When importing, the summary says how many the file has and they're imported even if no connection is picked (the ones you already have aren't duplicated).
- **Linux package**: `build/linux/empaquetar.sh` builds `osat-linux.tar.gz` with the program, the icon and `instalar.sh`, which installs it for the user (no `sudo`) with an entry in the applications menu.
- **VNC remote desktop** in a tab, with noVNC: *VNC* protocol in the connection editor (host, port 5900 and password, stored in the system's credential store). Reached directly or *through* an SSH connection (*Proxy Jump*); to go through the server's own SSH, pick its SSH connection and use `localhost` as the host. The image scales to the tab, there's a text clipboard (Windows only, as with RDP), a *Ctrl+Alt+Del* button and a notice with *Reconnect* if it drops. Only servers with no authentication or a VNC password are supported; with VeNCrypt/TLS, RealVNC or Apple the tab says so.
- **Sites** section in the sidebar, above Workspaces: saved web pages that open in a tab with the native browser (WebView2 on Windows, WebKitGTK on Linux), keeping your login between restarts. Add them with **+** (name and address), edit or remove them with right-click, reorder by dragging and filter with the search. The section's globe, the **+** in a site's bar or `Ctrl+Shift+T` open an empty browser tab to type any address. The section folds and remembers its state. In Settings → General, *Websites* turns it off (closing open sites) and back on without restarting.
- Remote desktop through an **RD Gateway**: *RD Gateway* field in the RDP connection (for example `rds.company.com`, or `host:port`). It uses the same username, domain and password as the computer, with NTLM (no Kerberos). If the gateway asks you to approve the sign-in on your phone, the tab says so and waits up to 90 seconds; there's a single approval per connection (two the first time, if the computer's certificate has to be accepted). It can't be combined with Proxy Jump. The certificate notice says when it's the gateway's, and if the gateway rejects the password it asks again.
- Remote desktop: TLS 1.2 is used with the computer even if it offers 1.3. Windows 11 dropped the session with "internal error" before authentication when TLS 1.3 was negotiated. The log records which side ends a session, with what error and how much data went through.
- Importing from mRemoteNG brings each RDP connection's RD Gateway (also the one inherited from its folder). If it's set to "detect" or uses other credentials, it's imported anyway with a warning.
- **Password lock**: in Settings → Security you turn on a password osat asks for when it opens and after the chosen idle minutes (0 = never). While osat is locked no connection opens (not even *Restore session on open*) and the ones already open keep running behind it. On Windows you can also unlock with Windows Hello, if the PC has it; its prompt appears only once osat is in front (if it locked minimized or behind another app, it waits until you come back to the window). It's a lock screen: it doesn't encrypt the credentials and, if you forget the password, osat won't open.

### Changed

- The Claude Code bridge is set up in Settings → **Claude MCP**; there's no sidebar button anymore.
- The SFTP browser bar is icons only and, in a narrow pane, rearranges itself instead of getting cut off.
- The transfers panel collapses on its own 2 seconds after everything finished fine.
- Go dependencies are no longer copied into the repository (`vendor/`): they're downloaded when building.
