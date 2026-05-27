$ErrorActionPreference = "Stop"

$repoRoot = Resolve-Path (Join-Path $PSScriptRoot "..")
Push-Location $repoRoot
try {
    git config core.hooksPath .githooks
    Write-Host "Enabled .githooks as the Git hooks directory."
}
finally {
    Pop-Location
}
