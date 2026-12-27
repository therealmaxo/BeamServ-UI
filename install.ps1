# Installs the BeamServ-UI app for Windows. Run it again to update. No admin rights needed.
#
#   irm https://raw.githubusercontent.com/therealmaxo/BeamServ-UI/main/install.ps1 | iex
#
# With options:
#   & ([scriptblock]::Create((irm https://raw.githubusercontent.com/therealmaxo/BeamServ-UI/main/install.ps1))) -Version 1.1.0 -Autostart
param([string]$Version = '', [switch]$Autostart)

$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
[Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12

$repo = 'https://github.com/therealmaxo/BeamServ-UI'
$from = if ($Version) { "$repo/releases/download/v$($Version.TrimStart('v'))" } else { "$repo/releases/latest/download" }
$file = 'beamserv-ui-app-windows-setup.exe'
$setup = Join-Path $env:TEMP $file

Write-Host 'Downloading BeamServ-UI ...'
Invoke-WebRequest -UseBasicParsing "$from/$file" -OutFile $setup
Invoke-WebRequest -UseBasicParsing "$from/SHA256SUMS" -OutFile "$setup.sums"
$line = Get-Content "$setup.sums" | Where-Object { ($_ -split '\s+\*?')[1] -eq $file }
$want = ($line -split '\s+')[0]
$got = (Get-FileHash $setup -Algorithm SHA256).Hash
Remove-Item "$setup.sums"
if (-not $want -or $want -ne $got) { Remove-Item $setup; throw 'Checksum mismatch' }

$result = (Start-Process $setup -ArgumentList '/S' -Wait -PassThru).ExitCode
Remove-Item $setup
if ($result -eq 3) { throw 'BeamServ-UI is running. Close its window first, then run the installer again.' }
if ($result) { throw "The installer ended with code $result" }

$dir = (Get-ItemProperty 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\BeamServ-UI').InstallLocation
$exe = Join-Path $dir 'BeamServ-UI.exe'
if ($Autostart) {
    $link = (New-Object -ComObject WScript.Shell).CreateShortcut((Join-Path ([Environment]::GetFolderPath('Startup')) 'BeamServ-UI.lnk'))
    $link.TargetPath = $exe
    $link.WorkingDirectory = $dir
    $link.Save()
}

Start-Process $exe -WorkingDirectory $dir
Write-Host 'BeamServ-UI is open. You also find it in the start menu.'
