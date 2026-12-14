<#
.SYNOPSIS
  Builds the TypeScript frontend and embeds it into a single Windows executable (redmine-tech-radar.exe).
#>
$ErrorActionPreference = "Stop"

$Root = Split-Path -Parent $MyInvocation.MyCommand.Path
$WebDir = Join-Path $Root "web"

Write-Host "==> 1/3 Building frontend (TypeScript + Vite)..."
Push-Location $WebDir
try {
    if (-not (Test-Path "node_modules")) {
        npm.cmd install
        if ($LASTEXITCODE -ne 0) { throw "npm install failed" }
    }
    npm.cmd run build
    if ($LASTEXITCODE -ne 0) { throw "npm run build failed" }
} finally {
    Pop-Location
}

Write-Host "==> 2/3 Running Go tests..."
Push-Location $Root
try {
    $goExe = (Get-Command go -ErrorAction SilentlyContinue).Source
    if (-not $goExe) {
        $goExe = "C:\Program Files\Go\bin\go.exe"
    }
    & $goExe test ./...
    if ($LASTEXITCODE -ne 0) { throw "go test failed" }

    Write-Host "==> 3/3 Building single executable (redmine-tech-radar.exe)..."
    & $goExe build -trimpath -ldflags "-s -w" -o redmine-tech-radar.exe ./cmd/server
    if ($LASTEXITCODE -ne 0) { throw "go build failed" }

    $item = Get-Item "redmine-tech-radar.exe"
    Write-Host ("Done! Built {0} ({1:N2} MB)" -f $item.Name, ($item.Length / 1MB))
} finally {
    Pop-Location
}
