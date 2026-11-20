param([Parameter(Mandatory = $true)][string]$ReleaseId)

$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot
$frontend = Join-Path $root "frontend"
$stage = Join-Path $root "dist\frontend-$ReleaseId"
$archive = Join-Path $root "dist\tbh-frontend-$ReleaseId.zip"

New-Item -ItemType Directory -Force -Path $stage | Out-Null
Copy-Item (Join-Path $frontend "package.json"), (Join-Path $frontend "package-lock.json"),
          (Join-Path $frontend "next.config.js"), (Join-Path $frontend "postcss.config.js"),
          (Join-Path $frontend "tailwind.config.js"), (Join-Path $frontend "tsconfig.json"),
          (Join-Path $frontend "next-env.d.ts") -Destination $stage
Copy-Item (Join-Path $frontend "public"), (Join-Path $frontend "src"), (Join-Path $frontend "scripts") -Destination $stage -Recurse

$next = Join-Path $stage ".next"
New-Item -ItemType Directory -Force -Path $next | Out-Null
Copy-Item (Join-Path $frontend ".next\BUILD_ID"), (Join-Path $frontend ".next\prerender-manifest.json"),
          (Join-Path $frontend ".next\routes-manifest.json") -Destination $next
foreach ($dir in @("build", "server", "static", "types", "diagnostics")) {
  Copy-Item (Join-Path $frontend ".next\$dir") -Destination $next -Recurse
}

if (Test-Path $archive) { Remove-Item -LiteralPath $archive -Force }
Compress-Archive -Path (Join-Path $stage "*") -DestinationPath $archive -CompressionLevel Optimal
Get-Item $archive | Select-Object FullName, Length
Get-FileHash $archive -Algorithm SHA256
