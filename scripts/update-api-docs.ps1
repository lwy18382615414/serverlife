$ErrorActionPreference = "Stop"

$repoRoot = Resolve-Path (Join-Path $PSScriptRoot "..")
Push-Location $repoRoot
try {
    go run ./cmd/api-docs
}
finally {
    Pop-Location
}
