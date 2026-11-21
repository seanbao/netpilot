# Run from a Windows x64 Flutter/Visual Studio development environment.
# For administrator/TUN mode, install the entire bundle together under Program Files\NetPilot
# with inherited administrator-only write access. Portable, user-writable copies support ordinary proxy mode.
param([switch]$BuildInstaller)

$ErrorActionPreference = 'Stop'
$root = Split-Path $PSScriptRoot
$oldOS, $oldArch, $oldCgo = $env:GOOS, $env:GOARCH, $env:CGO_ENABLED
Push-Location $root
try {
    $env:GOOS, $env:GOARCH, $env:CGO_ENABLED = 'windows', 'amd64', '0'
    $version = (Select-String -Path ui/flutter/pubspec.yaml -Pattern '^version: (\S+)$').Matches[0].Groups[1].Value
    $daemon = 'bin/desktop/windows/netpilot-desktopd.exe'
    New-Item -Force -ItemType Directory (Split-Path $daemon) | Out-Null
    go build -ldflags "-H=windowsgui -X github.com/seanbao/netpilot/internal/desktophost.releaseVersion=$version" -o $daemon ./cmd/netpilot-desktopd
    if ($LASTEXITCODE -ne 0) { throw 'Windows daemon build failed' }

    $wintun = 'third_party/mihomo/third_party/sing-tun/internal/wintun'
    $wintunHash = (Get-FileHash (Join-Path $wintun 'amd64/wintun.dll') -Algorithm SHA256).Hash
    if ($wintunHash -ne 'e5da8447dc2c320edc0fc52fa01885c103de8c118481f683643cacc3220dafce') {
        throw 'The embedded amd64 DLL differs from the recorded Wintun 0.14.1 binary.'
    }

    Push-Location ui/flutter
    try {
        flutter build windows --release
        if ($LASTEXITCODE -ne 0) { throw 'Windows release build failed' }
    } finally { Pop-Location }

    $bundle = 'ui/flutter/build/windows/x64/runner/Release'
    $required = @('netpilot.exe', 'netpilot-desktopd.exe', 'flutter_windows.dll',
                  'data/app.so', 'data/icudtl.dat', 'data/flutter_assets/AssetManifest.bin')
    New-Item -Force -ItemType Directory (Join-Path $bundle 'licenses') | Out-Null
    $wintunNotice = 'licenses/wintun-0.14.1.txt'
    Copy-Item (Join-Path $wintun 'prebuilt-binaries-license.txt') (Join-Path $bundle $wintunNotice) -Force
    $required += $wintunNotice
    $sources = @{
        'netpilot-desktopd.exe' = $daemon
        $wintunNotice = (Join-Path $wintun 'prebuilt-binaries-license.txt')
    }
    foreach ($asset in (Get-ChildItem 'ui/flutter/assets/legal' -File)) {
        $sources["data/flutter_assets/assets/legal/$($asset.Name)"] = $asset.FullName
    }

    # Flutter's engine uses the Visual C++ runtime. Ship the x64
    # redistributable from the build toolchain for clean portable installs.
    $runtime = @('msvcp140.dll', 'vcruntime140.dll', 'vcruntime140_1.dll')
    $redist = $env:VCToolsRedistDir
    if (!$redist) {
        $vswhere = Join-Path ${env:ProgramFiles(x86)} 'Microsoft Visual Studio/Installer/vswhere.exe'
        if (Test-Path $vswhere) {
            $vs = & $vswhere -latest -products '*' -requires Microsoft.VisualStudio.Component.VC.Tools.x86.x64 -property installationPath
            if ($vs) {
                $versionFile = Join-Path $vs 'VC/Auxiliary/Build/Microsoft.VCRedistVersion.default.txt'
                if (Test-Path $versionFile) {
                    $redist = Join-Path $vs ('VC/Redist/MSVC/' + (Get-Content -Raw $versionFile).Trim())
                }
            }
        }
    }
    if (!$redist) { throw 'The x64 Visual C++ redistributable directory is required.' }
    $crt = Get-ChildItem (Join-Path $redist 'x64/Microsoft.VC*.CRT') -Directory | Select-Object -First 1
    if (!$crt) { throw 'The x64 Visual C++ CRT files are missing.' }
    foreach ($dll in (Get-ChildItem (Join-Path $crt.FullName '*.dll') -File)) {
        Copy-Item -LiteralPath $dll.FullName -Destination $bundle -Force
        $sources[$dll.Name] = $dll.FullName
    }
    foreach ($name in $runtime) {
        if (!$sources.ContainsKey($name)) { throw "Redistributable does not supply $name" }
    }
    $required += $runtime
    foreach ($entry in $required) {
        if (!(Test-Path -PathType Leaf (Join-Path $bundle $entry))) { throw "Missing $entry" }
    }
    $build = (New-Item -Force -ItemType Directory build).FullName
    $zip = Join-Path $build "netpilot_${version}_windows_amd64.zip"
    $temp = Join-Path $build ("desktop-" + [guid]::NewGuid() + '.zip')
    try {
        Add-Type -AssemblyName System.IO.Compression.FileSystem
        [IO.Compression.ZipFile]::CreateFromDirectory((Resolve-Path $bundle).Path, $temp)
        $archive = [IO.Compression.ZipFile]::OpenRead($temp)
        try {
            $paths = $archive.Entries | ForEach-Object { $_.FullName.Replace('\', '/') }
            foreach ($entry in $required) {
                if ($entry -notin $paths) { throw "Missing archive entry $entry" }
            }
            foreach ($name in $sources.Keys) {
                $entry = $archive.Entries | Where-Object { $_.FullName.Replace('\', '/') -eq $name }
                if (@($entry).Count -ne 1) { throw "Expected one archive entry for $name" }
                $stream = $entry.Open()
                try { $actual = (Get-FileHash -InputStream $stream -Algorithm SHA256).Hash }
                finally { $stream.Dispose() }
                if ($actual -ne (Get-FileHash -LiteralPath $sources[$name] -Algorithm SHA256).Hash) {
                    throw "Archived $name differs from its build input"
                }
            }
        } finally { $archive.Dispose() }
        Move-Item -Force $temp $zip
        Write-Output "Verified $zip. For TUN, install the full bundle in a protected Program Files directory."
    } finally { if (Test-Path $temp) { Remove-Item $temp } }

    if ($BuildInstaller) {
        $iscc = Get-Command ISCC.exe -CommandType Application -ErrorAction SilentlyContinue |
            Select-Object -First 1 -ExpandProperty Source
        if (!$iscc) {
            $candidates = foreach ($programs in @($env:ProgramFiles, ${env:ProgramFiles(x86)})) {
                if ($programs) {
                    Join-Path $programs 'Inno Setup 7/ISCC.exe'
                    Join-Path $programs 'Inno Setup 6/ISCC.exe'
                }
            }
            $iscc = $candidates | Where-Object { Test-Path -LiteralPath $_ -PathType Leaf } | Select-Object -First 1
            if (!$iscc) {
                throw 'Install Inno Setup 6.3 or later and add ISCC.exe to PATH.'
            }
        }
        $stage = New-Item -ItemType Directory (Join-Path $build ('installer-' + [guid]::NewGuid()))
        try {
            # Compile from the exact archive that passed the package checks.
            $source = Join-Path $stage.FullName 'bundle'
            [IO.Compression.ZipFile]::ExtractToDirectory($zip, $source)
            $name = "netpilot_${version}_windows_amd64_setup"
            & $iscc "/DBundleDir=$source" "/DAppVersion=$version" "/O$($stage.FullName)" "/F$name" (Join-Path $PSScriptRoot 'netpilot_windows_installer.iss')
            if ($LASTEXITCODE -ne 0) { throw 'Windows installer build failed' }
            $setup = Join-Path $stage.FullName "$name.exe"
            if (!(Test-Path -LiteralPath $setup -PathType Leaf) -or (Get-Item -LiteralPath $setup).Length -eq 0) {
                throw 'Inno Setup did not produce the Windows installer'
            }
            Move-Item -LiteralPath $setup -Destination $build -Force
            Write-Output "Built $(Join-Path $build "$name.exe")"
        } finally { Remove-Item -LiteralPath $stage.FullName -Recurse -Force }
    }
} finally {
    $env:GOOS, $env:GOARCH, $env:CGO_ENABLED = $oldOS, $oldArch, $oldCgo
    Pop-Location
}
