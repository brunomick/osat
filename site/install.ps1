# Installs osat on Windows, from PowerShell:
#
#   irm https://brunomick.github.io/osat/install.ps1 | iex
#
# It downloads the installer of the latest version from GitHub, checks it against the release's SHA256SUMS and
# runs it without questions. osat installs for this user (%LOCALAPPDATA%\Programs\OSAT), without administrator
# permissions, and then updates itself.
#
# Source: https://github.com/brunomick/osat/blob/main/site/install.ps1

# Everything is inside this block, run when its last line arrives: if the download is cut halfway, nothing
# runs. Errors end the block, not the PowerShell window (iex runs in the user's session: no exit here).
& {
  $ErrorActionPreference = 'Stop'
  $ProgressPreference = 'SilentlyContinue' # Invoke-WebRequest is many times slower with its progress bar
  $es = (Get-UICulture).TwoLetterISOLanguageName -eq 'es'
  # This file is ASCII only: GitHub Pages serves it without a charset, and irm in Windows PowerShell 5.1 then
  # reads it as Latin-1, so an accented letter written here would come out broken. They're made from their code.
  $a = [char]0xE1; $e = [char]0xE9; $o = [char]0xF3; $u = [char]0xFA
  function Say($textEs, $textEn) { if ($es) { Write-Host $textEs } else { Write-Host $textEn } }
  function Fail($textEs, $textEn) { if ($es) { throw $textEs } else { throw $textEn } }

  $tmp = Join-Path ([IO.Path]::GetTempPath()) ('osat-' + [guid]::NewGuid())
  try {
    if (-not [Environment]::Is64BitOperatingSystem) {
      Fail 'osat para Windows es solo para Windows de 64 bits.' 'osat for Windows is only for 64-bit Windows.'
    }
    if (Get-Process osat -ErrorAction SilentlyContinue) {
      Fail "osat est$a abierto: cerralo y volv$e a correr este comando." 'osat is open: close it and run this command again.'
    }
    # Windows PowerShell 5.1 on older systems doesn't offer TLS 1.2 by default, and GitHub requires it.
    [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12

    $rel = Invoke-RestMethod https://api.github.com/repos/brunomick/osat/releases/latest
    $setup = $rel.assets | Where-Object { $_.name -like '*-windows-x64-setup.exe' } | Select-Object -First 1
    $sums = $rel.assets | Where-Object { $_.name -eq 'SHA256SUMS' } | Select-Object -First 1
    if (-not $setup -or -not $sums) {
      Fail "La ${u}ltima versi${o}n de osat no trae el instalador para Windows." 'The latest osat version has no Windows installer.'
    }

    Say "Bajando osat $($rel.tag_name)..." "Downloading osat $($rel.tag_name)..."
    New-Item -ItemType Directory $tmp | Out-Null
    $exe = Join-Path $tmp $setup.name
    Invoke-WebRequest -UseBasicParsing $setup.browser_download_url -OutFile $exe
    Invoke-WebRequest -UseBasicParsing $sums.browser_download_url -OutFile (Join-Path $tmp SHA256SUMS)

    # The release's list of sha256 (lines "<hash>  <file>", as sha256sum writes them).
    $want = Get-Content (Join-Path $tmp SHA256SUMS) | ForEach-Object {
      if ($_ -match '^([0-9a-fA-F]{64}) [ *](.+)$' -and $Matches[2] -eq $setup.name) { $Matches[1] }
    } | Select-Object -First 1
    if (-not $want -or (Get-FileHash -Algorithm SHA256 $exe).Hash -ne $want) {
      Fail "El instalador bajado no coincide con el de la versi${o}n publicada: no se instal$o nada." 'The downloaded installer does not match the published one: nothing was installed.'
    }

    Say 'Instalando osat...' 'Installing osat...'
    $p = Start-Process $exe -ArgumentList '/S' -Wait -PassThru
    if ($p.ExitCode -ne 0) {
      Fail "El instalador de osat termin$o con error ($($p.ExitCode))." "The osat installer ended with an error ($($p.ExitCode))."
    }
    Say "Listo: busc$a `"OSAT`" en el men$u Inicio. osat se actualiza solo." 'Done: look for "OSAT" in the Start menu. osat updates itself.'
  } catch {
    Write-Host $_.Exception.Message -ForegroundColor Red
  } finally {
    Remove-Item -Recurse -Force $tmp -ErrorAction SilentlyContinue
  }
}
