# Installs fshub on the Windows FS host: copies fshub.exe, opens the
# firewall for the bus, and starts fshub when you log in.
#
# Run from an elevated PowerShell (Run as administrator):
#   powershell -ExecutionPolicy Bypass -File install\windows\install.ps1 -Exe .\fshub.exe
#
# Windows blocks inbound multicast and broadcast for programs it doesn't
# know; without these rules the other fshub hosts can't see this one.

param(
    [string]$Exe = ".\fshub.exe",
    [string]$Dir = "$env:ProgramFiles\fshub"
)

$ErrorActionPreference = "Stop"
if (-not ([Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) {
    throw "Run this from an elevated PowerShell (Run as administrator)."
}

New-Item -ItemType Directory -Force $Dir | Out-Null
Copy-Item $Exe (Join-Path $Dir "fshub.exe") -Force
$prog = Join-Path $Dir "fshub.exe"

# One rule for the program (multicast, broadcast, unicast UDP, TCP requests,
# the web page on 8600 and CSV panels on 8080), private networks only.
Get-NetFirewallRule -DisplayName "fshub" -ErrorAction SilentlyContinue | Remove-NetFirewallRule
New-NetFirewallRule -DisplayName "fshub" -Direction Inbound -Program $prog -Action Allow -Profile Private,Domain | Out-Null

# Start at log-in (the simulator runs in the user's session).
$startup = [Environment]::GetFolderPath("Startup")
$lnk = Join-Path $startup "fshub.lnk"
$sh = New-Object -ComObject WScript.Shell
$s = $sh.CreateShortcut($lnk)
$s.TargetPath = $prog
$s.WindowStyle = 7 # minimised
$s.Save()

Write-Host "fshub installed in $Dir; it starts when you log in. Run fshub.exe to see its window."
Write-Host "If your network is set to Public, change it to Private (Settings > Network) so the rule applies."
