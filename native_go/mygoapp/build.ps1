param([string]$Go, [string]$UcrtBin, [string]$WinRes, [int]$Jobs = 4, [switch]$Test)
$ErrorActionPreference = 'Stop'
& (Join-Path $PSScriptRoot '../../build-single.ps1') @PSBoundParameters
