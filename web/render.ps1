# SPDX-License-Identifier: GPL-3.0-or-later
# 预览只用合成数据，隔离本机的角色素材目录。
$ErrorActionPreference = 'Stop'
Push-Location (Split-Path -Parent $PSScriptRoot)
try {
    $env:ODDWARD_STATION_OUT = Join-Path $PWD 'artifacts/website/screens'
    $env:ODDWARD_PREVIEW_CHAR_ASSETS_DIR = Join-Path $env:ODDWARD_STATION_OUT 'fixtures-empty'
    New-Item -ItemType Directory -Force $env:ODDWARD_STATION_OUT | Out-Null
    pwsh -File scripts/go.ps1 test -count=1 ./internal/launcher -run '^TestRender(Station|Library|LandingHome)$'
    if ($LASTEXITCODE) { throw '原生界面渲染失败' }
} finally {
    Pop-Location
}
