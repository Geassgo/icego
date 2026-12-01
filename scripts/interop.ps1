# IceGo 互操作测试脚本（官方 ZeroC Ice for Python 服务端）
#
# 前置条件（一次性）：
#   python -m venv $env:TEMP\icego-interop
#   $env:TEMP\icego-interop\Scripts\python.exe -m pip install zeroc-ice==3.8.3
#
# 用法：
#   powershell -ExecutionPolicy Bypass -File scripts\interop.ps1
#   powershell -ExecutionPolicy Bypass -File scripts\interop.ps1 -Port 20000

param(
    [int]$Port = 10000,
    [string]$Venv = (Join-Path $env:TEMP "icego-interop")
)

$ErrorActionPreference = "Stop"

$root = Split-Path -Parent $PSScriptRoot
$serverDir = Join-Path $root "testdata\interop\server_py"
$sliceFile = Join-Path $root "testdata\interop\slice\Demo.ice"

$python = Join-Path $Venv "Scripts\python.exe"
$slice2py = Join-Path $Venv "Scripts\slice2py.exe"
if (-not (Test-Path $python)) {
    throw "未找到 venv: $Venv。请先创建 venv 并安装 zeroc-ice==3.8.3"
}
if (-not (Test-Path $slice2py)) {
    throw "未找到 slice2py: $slice2py。请确认已安装 zeroc-ice"
}

Push-Location $serverDir
try {
    Write-Host "生成 Python 桩代码..."
    & $slice2py --output-dir . $sliceFile
    if ($LASTEXITCODE -ne 0) { throw "slice2py 执行失败" }

    $endpoint = "tcp -h 127.0.0.1 -p $Port"
    $env:ICE_INTEROP_ENDPOINT = $endpoint
    $stdoutLog = Join-Path $env:TEMP "icego-interop-server.log"
    $stderrLog = Join-Path $env:TEMP "icego-interop-server.err.log"

    Write-Host "启动服务端: $endpoint"
    $proc = Start-Process -FilePath $python -ArgumentList "server.py" `
        -WorkingDirectory $serverDir `
        -RedirectStandardOutput $stdoutLog `
        -RedirectStandardError $stderrLog `
        -PassThru

    try {
        $deadline = (Get-Date).AddSeconds(30)
        while ((Get-Date) -lt $deadline) {
            if (Test-Path $stdoutLog) {
                $content = Get-Content $stdoutLog -Raw -ErrorAction SilentlyContinue
                if ($content -and $content.Contains("interop server listening")) { break }
            }
            if ($proc.HasExited) {
                throw "服务端提前退出，stderr: $(Get-Content $stderrLog -Raw -ErrorAction SilentlyContinue)"
            }
            Start-Sleep -Milliseconds 200
        }

        $env:ICE_INTEROP_ADDR = "127.0.0.1:$Port"
        Write-Host "运行 Go 互操作测试..."
        Push-Location $root
        try {
            & go test ./ice -run TestInterop -v -count=1
            $exitCode = $LASTEXITCODE
        } finally {
            Pop-Location
        }
        if ($exitCode -ne 0) { throw "互操作测试失败，exit=$exitCode" }
        Write-Host "互操作测试通过"
    } finally {
        if (-not $proc.HasExited) {
            Stop-Process -Id $proc.Id -Force -ErrorAction SilentlyContinue
        }
    }
} finally {
    Pop-Location
}
