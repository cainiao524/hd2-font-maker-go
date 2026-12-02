param([string]$Go, [string]$UcrtBin, [string]$WinRes, [int]$Jobs = 4)
$ErrorActionPreference = 'Stop'
& (Join-Path $PSScriptRoot 'build-single.ps1') @PSBoundParameters -Test
