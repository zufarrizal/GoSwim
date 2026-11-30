$ErrorActionPreference = "Stop"

go test -count=1 ./...
if ($LASTEXITCODE -ne 0) { exit 1 }

if (-not (Test-Path "build\bin\libcef.dll")) {
    & "$PSScriptRoot\setup-cef.ps1"
}

go build -ldflags="-s -w -H windowsgui" -o build\bin\GoSwim.exe .
if ($LASTEXITCODE -ne 0) { exit 1 }

New-Item -ItemType Directory -Force "dist" | Out-Null
$zipPath = "dist\GoSwim-win-x64-portable.zip"
if (Test-Path $zipPath) { Remove-Item $zipPath -Force }
Compress-Archive -Path "build\bin\*" -DestinationPath $zipPath -CompressionLevel Optimal
Write-Host "Built portable archive: $zipPath"

$iscc = Get-Command "iscc.exe" -ErrorAction SilentlyContinue
if (-not $iscc -and (Test-Path "C:\Program Files (x86)\Inno Setup 6\ISCC.exe")) {
    $iscc = Get-Item "C:\Program Files (x86)\Inno Setup 6\ISCC.exe"
}
if ($iscc) {
    & $iscc.Source "installer\GoSwim.iss"
    Write-Host "Built Windows installer: dist\GoSwim-Setup-win-x64.exe"
} else {
    Write-Host "Inno Setup (ISCC.exe) not found locally; skipped GoSwim-Setup-win-x64.exe (GitHub Actions builds it automatically)."
}
