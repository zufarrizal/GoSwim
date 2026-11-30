$ErrorActionPreference = "Stop"

$cefDir = "third_party\cef"
$binDir = "build\bin"
New-Item -ItemType Directory -Force $cefDir, $binDir | Out-Null

$extracted = Get-ChildItem $cefDir -Directory | Select-Object -First 1
if (-not $extracted) {
    $idx = Invoke-RestMethod "https://cef-builds.spotifycdn.com/index.json"
    $ver = $idx.windows64.versions | Where-Object { $_.channel -eq "stable" } | Select-Object -First 1
    $file = ($ver.files | Where-Object { $_.type -eq "minimal" }).name
    $url = "https://cef-builds.spotifycdn.com/$file"
    $archive = Join-Path $cefDir "cef.tar.bz2"

    Write-Host "Downloading CEF: $url"
    curl.exe -sSL -o $archive $url
    tar -xf $archive -C $cefDir
    $extracted = Get-ChildItem $cefDir -Directory | Select-Object -First 1
}

Copy-Item "$($extracted.FullName)\Release\*" $binDir -Recurse -Force
Copy-Item "$($extracted.FullName)\Resources\*" $binDir -Recurse -Force
Write-Host "CEF runtime ready in $binDir"
