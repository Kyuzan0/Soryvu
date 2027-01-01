param([switch]$Distribution)
$ErrorActionPreference = 'Stop'
Set-Location (Join-Path $PSScriptRoot '..')
function Invoke-CheckedCommand {
    $command = $args[0]
    $parameters = $args[1..($args.Count-1)]
    & $command @parameters
    if ($LASTEXITCODE -ne 0) { throw "Command failed: $($args[0])" }
}
Invoke-CheckedCommand npm.cmd run version:check
$version = (Get-Content package.json -Raw | ConvertFrom-Json).version
if ($version -notmatch '^(0|[1-9][0-9]{0,5})\.(0|[1-9][0-9]?)\.(0|[1-9][0-9]?)$') { throw 'Use stable major.minor.patch, minor and patch below 100' }
$parts = $version.Split('.')
$code = 10000*[int]$parts[0]+100*[int]$parts[1]+[int]$parts[2]
if ($code -lt 1 -or $code -gt 2099999999) { throw 'Invalid versionCode' }
$kind = if ($Distribution) { 'release' } else { 'local' }
$out = Join-Path $PWD "build/$kind/v$version"
$stage = Join-Path $out 'assets'
$mobile = Get-Content mobile/mygo.json -Raw | ConvertFrom-Json
if ($Distribution -and (!$mobile.android.keystore -or !$mobile.android.keyAlias -or !$env:MYGO_ANDROID_KEYSTORE_PASSWORD)) {
    throw 'Distribution requires a configured Android release key'
}
Invoke-CheckedCommand go tool mygo build -platform windows/amd64 -skip-installer -o "$out/desktop"
$desktopDir = Join-Path $out 'desktop/windows-amd64'
$installer = Join-Path $desktopDir "soryvu-setup-$version-amd64.exe"
$makensis = (Get-Command makensis -ErrorAction SilentlyContinue).Source
if (-not $makensis) {
    $candidates = @(
        "$env:ProgramFiles(x86)\NSIS\makensis.exe",
        "$env:ProgramFiles\NSIS\makensis.exe"
    )
    $mygoNsis = Get-ChildItem -Directory "$env:LOCALAPPDATA\mygo" -Filter "nsis-*" -ErrorAction SilentlyContinue | Sort-Object Name -Descending | Select-Object -First 1
    if ($mygoNsis) {
        $candidates += (Join-Path $mygoNsis.FullName 'makensis.exe')
        $candidates += (Join-Path $mygoNsis.FullName 'Bin\makensis.exe')
    }
    $makensis = $candidates | Where-Object { $_ -and (Test-Path $_) } | Select-Object -First 1
}
if (-not $makensis) { throw 'NSIS compiler (makensis.exe) not found for Program Files installer' }
Invoke-CheckedCommand $makensis "/DVERSION=$version" "/DSRC_DIR=$desktopDir" "/DOUT_FILE=$installer" "$PSScriptRoot\soryvu-installer.nsi"
$flags = if (!$Distribution) { '-debug' }
$androidArgs = @('tool','mygo','build','-platform','android/arm64','-o',"$out/mobile")
if ($flags) { $androidArgs += $flags }
Invoke-CheckedCommand go @androidArgs ./mobile
$apk = Get-ChildItem -Path $PWD -Recurse -Filter "soryvu-mobile-$version.apk" | Where-Object { $_.FullName -like "*$kind*v$version*" } | Sort-Object LastWriteTime -Descending | Select-Object -First 1 -ExpandProperty FullName
if (-not $apk) { $apk = "$out/mobile/android/soryvu-mobile-$version.apk" }
$sdk = if ($env:ANDROID_HOME) { $env:ANDROID_HOME } else { "$env:LOCALAPPDATA/Android/Sdk" }
$buildToolsRoot = Join-Path $sdk 'build-tools'
$latestTools = Get-ChildItem -Directory -Path $buildToolsRoot -ErrorAction SilentlyContinue | Sort-Object { try { [version]$_.Name } catch { [version]'0.0.0' } } -Descending | Select-Object -First 1
if (-not $latestTools) { throw "Android build-tools not found under $buildToolsRoot" }
$tools = $latestTools.FullName
Invoke-CheckedCommand "$tools/apksigner.bat" verify $apk
$info = & "$tools/aapt2.exe" dump badging $apk
if ($LASTEXITCODE -ne 0 -or !$info -or !$info[0].Contains("versionCode='$code'") -or !$info[0].Contains("versionName='$version'") -or !$info[0].Contains("name='local.soryvu.receiver'")) { throw 'APK metadata mismatch' }
New-Item -ItemType Directory -Force -Path $stage | Out-Null
$hashes = foreach ($file in @($installer,$apk)) {
    Copy-Item -LiteralPath $file -Destination $stage
    $name = Split-Path $file -Leaf
    (Get-FileHash "$stage/$name" -Algorithm SHA256).Hash.ToLowerInvariant() + '  ' + $name
}
$hashes | Set-Content -Encoding ascii "$stage/SHA256SUMS.txt"
Write-Output "Soryvu v$version ($kind) $stage"
