# Builds fshub for the FS host (Windows), for Raspberry Pis and for Linux
# PCs and tablets.
#   powershell -File install\build.ps1
# Output in dist\: fshub.exe, fshub-linux-arm (Pi 2/3/4/5, 32-bit OS),
# fshub-linux-arm64 (Pi 3/4/5, 64-bit OS), fshub-linux-amd64 (Intel and
# AMD Linux). Each is one file with no dependencies.
$ErrorActionPreference = "Stop"
New-Item -ItemType Directory -Force dist | Out-Null
$env:CGO_ENABLED = "0"
go build -o dist\fshub.exe .
$env:GOOS = "linux"
$env:GOARCH = "arm"; $env:GOARM = "7"
go build -o dist\fshub-linux-arm .
Remove-Item Env:GOARM
$env:GOARCH = "arm64"
go build -o dist\fshub-linux-arm64 .
$env:GOARCH = "amd64"
go build -o dist\fshub-linux-amd64 .
Remove-Item Env:GOOS, Env:GOARCH, Env:CGO_ENABLED
Copy-Item install\pi\fshub.service, install\pi\install.sh, install\linux\fshub.desktop dist\
Get-ChildItem dist
