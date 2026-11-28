# Builds every test package and the fshub app to fixed paths under
# %LOCALAPPDATA%\fshub\testbin, then runs the tests. go test builds a new
# temporary executable each time, and Windows asks for network permission
# for each one that opens a LAN socket; fixed paths are asked once.
# The default tests stay on loopback, so plain go test ./... is fine for
# them. Use this script for -Tags integration (the bus UDP transport test,
# live sim tests).
# Usage: install\test.ps1 [-Only <package substring>] [-Run <regex>] [-NoRun] [-Tags integration]
param([string]$Only = "", [string]$Run = "", [switch]$NoRun, [string]$Tags = "")
$ErrorActionPreference = "Continue"
$bin = Join-Path $env:LOCALAPPDATA "fshub\testbin"
New-Item -ItemType Directory -Force $bin | Out-Null
Set-Location (Split-Path $PSScriptRoot)
go build -o (Join-Path $bin "fshub.exe") .
if (-not $?) { exit 1 }
$pkgs = go list -f '{{if or .TestGoFiles .XTestGoFiles}}{{.ImportPath}}|{{.Dir}}{{end}}' ./... | Where-Object { $_ -and $_.Contains($Only) }
$failed = @()
foreach ($line in $pkgs) {
  $ip, $dir = $line.Split("|")
  $name = ($ip -replace '^github.com/irai/fshub/?', '' -replace '[/\\]', '_')
  if ($name -eq "") { $name = "root" }
  $exe = Join-Path $bin "$name.test.exe"
  $args = @("test", "-c", "-o", $exe)
  if ($Tags) { $args += "-tags=$Tags" }
  & go @args $ip
  if (-not $?) { $failed += "$ip (build)"; continue }
  if ($NoRun) { continue }
  Push-Location $dir
  $targs = @("-test.count=1")
  if ($Run) { $targs += "-test.run=$Run" }
  $out = & $exe @targs 2>&1
  $ok = $LASTEXITCODE -eq 0
  Pop-Location
  if ($ok) { "ok   $ip" } else { "FAIL $ip"; $out | Select-Object -Last 30; $failed += $ip }
}
if ($failed.Count -gt 0) { "FAILED: $($failed -join ', ')"; exit 1 }
"all passed"
