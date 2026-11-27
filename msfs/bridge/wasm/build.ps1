<#
.SYNOPSIS
Builds the fshub bridge WASM module and its Community package.

.DESCRIPTION
Compiles src\*.c as C++ with the clang that ships with the MSFS 2024 SDK,
links MSFS_WasmVersions.a (needed for the sim to treat it as a 2024 module),
and writes build\fshub-bridge\ (manifest.json, layout.json,
modules\fshub_bridge.wasm), and copies it to release\fshub-bridge, which
is committed: fshub embeds it and installs it into the Community folder at
startup.

.PARAMETER Sdk
MSFS 2024 SDK root. Defaults to $env:MSFS2024_SDK, then $env:MSFS_SDK.

.PARAMETER Install
Community folder to copy the package into after building (optional).
#>
param(
    [string]$Sdk = $(if ($env:MSFS2024_SDK) { $env:MSFS2024_SDK } else { $env:MSFS_SDK }),
    [string]$Install = ""
)

$ErrorActionPreference = 'Stop'
$here = Split-Path -Parent $MyInvocation.MyCommand.Path

if (-not $Sdk -or -not (Test-Path $Sdk)) {
    throw "MSFS 2024 SDK not found: pass -Sdk or set MSFS2024_SDK"
}
$wasm = Join-Path $Sdk 'WASM'
$sysroot = Join-Path $wasm 'wasi-sysroot'
$include = Join-Path $wasm 'include'

# The 2024 SDK ships only clang-cl.exe; in gcc driver mode it takes the same
# arguments as clang.exe.
$driver = @()
$clang = Join-Path $wasm 'llvm\bin\clang.exe'
if (-not (Test-Path $clang)) {
    $clang = Join-Path $wasm 'llvm\bin\clang-cl.exe'
    $driver = @('--driver-mode=gcc')
}
if (-not (Test-Path $clang)) {
    $c = Get-Command clang -ErrorAction SilentlyContinue
    if (-not $c) { throw "clang not found in $wasm\llvm\bin or on PATH" }
    $clang = $c.Source
    $driver = @()
}
$versions = Get-ChildItem -Path $wasm -Recurse -Filter 'MSFS_WasmVersions.a' -ErrorAction SilentlyContinue | Select-Object -First 1
if (-not $versions) {
    throw "MSFS_WasmVersions.a not found under $wasm (needed for MSFS 2024 modules)"
}

$obj = Join-Path $here 'build\obj'
$pkg = Join-Path $here 'build\fshub-bridge'
New-Item -ItemType Directory -Force $obj, (Join-Path $pkg 'modules') | Out-Null

$cflags = @(
    '--target=wasm32-unknown-wasi', "--sysroot=$sysroot", "-I$include", "-I$(Join-Path $include 'MSFS')",
    "-I$(Join-Path $Sdk 'SimConnect SDK\include')",
    '-Wno-ignored-attributes', '-Wno-deprecated-declarations', # warnings from the SDK's gauges.h
    '-D_MSFS_WASM=1', '-D__wasi__', '-D_LIBCPP_HAS_NO_THREADS', '-mthread-model', 'single',
    '-fno-exceptions', '-fms-extensions', '-fvisibility=hidden', '-ffunction-sections', '-fdata-sections',
    '-O2', '-Wall', '-x', 'c++', '-std=c++17'
    # after -Wall, which turns it back on
    '-Wno-unused-function'
)

$objects = @()
foreach ($src in Get-ChildItem (Join-Path $here 'src') -Filter '*.c') {
    $o = Join-Path $obj ($src.BaseName + '.o')
    & $clang @driver @cflags -c $src.FullName -o $o
    if ($LASTEXITCODE -ne 0) { throw "compile failed: $($src.Name)" }
    $objects += $o
}

$out = Join-Path $pkg 'modules\fshub_bridge.wasm'
$ldflags = @(
    '--target=wasm32-unknown-wasi', "--sysroot=$sysroot",
    '-Wl,--no-entry', '-Wl,--allow-undefined', '-Wl,--export-dynamic',
    '-Wl,--export=malloc', '-Wl,--export=free', '-Wl,--export=__wasm_call_ctors',
    '-Wl,--export-table', '-Wl,--gc-sections', '-Wl,--strip-debug',
    # the SDK keeps the compiler runtime in the sysroot, not where the
    # driver looks for it, so the default libraries are named here
    '-nodefaultlibs', '-lc++', '-lc++abi', '-lc',
    # no crt1.o: it is for WASI commands and imports a main() the module
    # does not have, which the sim cannot resolve; MSFS calls
    # __wasm_call_ctors and module_init itself
    '-nostartfiles',
    (Join-Path $sysroot 'lib\wasm32-wasi\libclang_rt.builtins-wasm32.a')
)
& $clang @driver @ldflags @objects $versions.FullName -o $out
if ($LASTEXITCODE -ne 0) { throw "link failed" }

Copy-Item (Join-Path $here 'package\manifest.json') (Join-Path $pkg 'manifest.json') -Force

# layout.json lists every file except itself and manifest.json
$content = @()
foreach ($f in Get-ChildItem $pkg -Recurse -File) {
    if ($f.Name -in 'layout.json', 'manifest.json') { continue }
    $rel = $f.FullName.Substring($pkg.Length + 1).Replace('\', '/')
    $content += [ordered]@{ path = $rel; size = $f.Length; date = $f.LastWriteTimeUtc.ToFileTimeUtc() }
}
$layout = [ordered]@{ content = $content } | ConvertTo-Json -Depth 4
[IO.File]::WriteAllText((Join-Path $pkg 'layout.json'), $layout)

Write-Host "built $out"

# release\fshub-bridge is committed and embedded in fshub (wasm.go), which
# installs it into the Community folder at startup
$release = Join-Path $here 'release\fshub-bridge'
if (Test-Path $release) { Remove-Item -Recurse -Force $release }
Copy-Item -Recurse $pkg $release
Write-Host "copied to $release (commit it so fshub can install it)"

if ($Install) {
    $dest = Join-Path $Install 'fshub-bridge'
    if (Test-Path $dest) { Remove-Item -Recurse -Force $dest }
    Copy-Item -Recurse $pkg $dest
    Write-Host "installed to $dest"
}
