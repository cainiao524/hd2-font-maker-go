# The returned FileInfo is the entire Windows release asset set. Never upload dist/*.
param([string]$Go, [string]$UcrtBin = 'C:\msys64\ucrt64\bin', [string]$WinRes, [int]$Jobs = 4, [switch]$SkipBuild)
$ErrorActionPreference = 'Stop'
if (!$Go) {
    $Go = Join-Path $PSScriptRoot '.toolchains/go1.27.4/go/bin/go.exe'
    if (!(Test-Path -LiteralPath $Go)) { $Go = (Get-Command go.exe -ErrorAction Stop).Source }
}
if (!$SkipBuild) {
    & (Join-Path $PSScriptRoot 'test.ps1') -Go $Go -WinRes $WinRes -UcrtBin $UcrtBin -Jobs $Jobs | Out-Host
}
$versionSource = Get-Content -Raw -LiteralPath (Join-Path $PSScriptRoot 'native_go/internal/release/version.go')
$match = [regex]::Match($versionSource, 'const Version = "(([0-9]+\.[0-9]+\.[0-9]+)(?:-test([1-9][0-9]*))?)"')
$version = $match.Groups[1].Value
# Windows uses the fourth numeric component for the test build number.
$fileVersion = '{0}.{1}' -f $match.Groups[2].Value, [int]$match.Groups[3].Value
$exe = Get-Item -LiteralPath (Join-Path $PSScriptRoot 'dist/HD2FontMaker.exe')
if (!$version -or $exe.VersionInfo.FileVersion -ne $fileVersion -or $exe.VersionInfo.ProductVersion -ne $version) {
    throw "Executable version does not match the release source ($version)"
}
$metadata = & $Go version -m $exe.FullName
if ($LASTEXITCODE -or !($metadata -match '\bbuild\s+-tags=singleexe\s*$')) { throw 'Not a singleexe build' }
$imports = & (Join-Path $UcrtBin 'objdump.exe') -p $exe.FullName
if ($LASTEXITCODE) { throw 'Unable to inspect executable imports' }
$dlls = @($imports | ForEach-Object { if ($_ -match 'DLL Name:\s*(\S+)') { $Matches[1] } })
# The statically linked x64 build imports only the Windows kernel and UCRT.
if (!$dlls.Count -or ($dlls | Where-Object { $_ -notmatch '^(kernel32|api-ms-win-crt-[a-z0-9-]+)\.dll$' })) {
    throw "Unexpected PE import table: $($dlls -join ', ')"
}
# Trimpath alone does not remove local Go module replacements or native __FILE__.
$binaryText = [Text.Encoding]::ASCII.GetString([IO.File]::ReadAllBytes($exe.FullName))
foreach ($localPath in @($PSScriptRoot, [Environment]::GetFolderPath('UserProfile'))) {
    if (!$localPath) { continue }
    foreach ($spelling in @($localPath, $localPath.Replace('\', '/'))) {
        if ($binaryText.IndexOf($spelling, [StringComparison]::OrdinalIgnoreCase) -ge 0) {
            throw 'Release contains a local checkout or profile path'
        }
    }
}
Write-Host "v$version  $($exe.Name)  $($exe.Length) bytes  SHA-256 $((Get-FileHash -LiteralPath $exe.FullName).Hash)"
$exe
