param([Parameter(Mandatory = $true)][string]$ReleaseId)

$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot
$stage = Join-Path $root "dist\migrations-$ReleaseId"
if (Test-Path $stage) { Remove-Item -LiteralPath $stage -Recurse -Force }
New-Item -ItemType Directory -Force -Path (Join-Path $stage "down") | Out-Null
Copy-Item (Join-Path $root "backend\migrations\*.sql") -Destination $stage
Copy-Item (Join-Path $root "backend\migrations\down\*.sql") -Destination (Join-Path $stage "down")
