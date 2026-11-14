# Run from a Windows x64 Flutter/Visual Studio development environment.
# For administrator/TUN mode, install the entire bundle together under Program Files\NetPilot
# with inherited administrator-only write access. Portable, user-writable copies support ordinary proxy mode.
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

    Push-Location ui/flutter
    try {
        flutter build windows --release
        if ($LASTEXITCODE -ne 0) { throw 'Windows release build failed' }
    } finally { Pop-Location }

    $bundle = 'ui/flutter/build/windows/x64/runner/Release'
    $required = @('netpilot.exe', 'netpilot-desktopd.exe', 'flutter_windows.dll',
                  'data/app.so', 'data/icudtl.dat', 'data/flutter_assets/AssetManifest.bin')
    # Flutter's runner links the Visual C++ runtime. Ship the x64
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
    if ($redist) {
        $crt = Get-ChildItem (Join-Path $redist 'x64/Microsoft.VC*.CRT') -Directory |
            Select-Object -First 1
        if ($crt) {
            Copy-Item (Join-Path $crt.FullName '*.dll') -Destination $bundle -Force
        }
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
        } finally { $archive.Dispose() }
        Move-Item -Force $temp $zip
        Write-Output "Verified $zip. For TUN, install the full bundle in a protected Program Files directory."
    } finally { if (Test-Path $temp) { Remove-Item $temp } }
} finally {
    $env:GOOS, $env:GOARCH, $env:CGO_ENABLED = $oldOS, $oldArch, $oldCgo
    Pop-Location
}
