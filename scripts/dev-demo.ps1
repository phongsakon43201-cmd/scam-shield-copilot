<#
.SYNOPSIS
    Launches the local Scam-Shield Co-Pilot E2E demo stack (ai-fastapi, backend-go, frontend-liff)
    in three cleanly titled PowerShell windows.
.DESCRIPTION
    Starts:
      1. ai-fastapi    on http://127.0.0.1:8000
      2. backend-go    on http://localhost:8080
      3. frontend-liff on http://localhost:5173
.EXAMPLE
    .\scripts\dev-demo.ps1
#>

[CmdletBinding()]
param()

$ErrorActionPreference = "Stop"

$RepoRoot = (Resolve-Path (Join-Path $PSScriptRoot "..")).Path
$AiDir = Join-Path $RepoRoot "ai-fastapi"
$BackendDir = Join-Path $RepoRoot "backend-go"
$FrontendDir = Join-Path $RepoRoot "frontend-liff"
$UvicornExe = Join-Path $AiDir ".venv\Scripts\uvicorn.exe"

if (-not (Test-Path $UvicornExe)) {
    throw "Missing ai-fastapi virtual environment at '$UvicornExe'. Create the venv and install dependencies first."
}
if (-not (Test-Path (Join-Path $BackendDir "cmd\server"))) {
    throw "Missing backend-go server entrypoint at '$BackendDir\cmd\server'."
}
if (-not (Test-Path (Join-Path $FrontendDir "package.json"))) {
    throw "Missing frontend-liff package.json at '$FrontendDir'."
}

$ShellExe = if (Get-Command pwsh -ErrorAction SilentlyContinue) { "pwsh" } else { "powershell.exe" }
$Ports = @(8000, 8080, 5173)
$StartupTimeoutSeconds = 120

function Stop-PortListeners {
    param([Parameter(Mandatory = $true)][int[]]$Ports)

    foreach ($port in $Ports) {
        $listeners = @(Get-NetTCPConnection -State Listen -LocalPort $port -ErrorAction SilentlyContinue)
        foreach ($listener in $listeners) {
            $ownerPid = [int]$listener.OwningProcess
            if ($ownerPid -and $ownerPid -ne $PID) {
                $process = Get-Process -Id $ownerPid -ErrorAction SilentlyContinue
                if ($process) {
                    Write-Host ("Stopping existing listener on port {0} (PID {1}, {2})..." -f $port, $ownerPid, $process.ProcessName) -ForegroundColor Yellow
                    Stop-Process -Id $ownerPid -Force -ErrorAction Stop
                }
            }
        }
    }
}

function Wait-ServiceReady {
    param(
        [Parameter(Mandatory = $true)][string]$Name,
        [Parameter(Mandatory = $true)][string[]]$Urls,
        [Parameter(Mandatory = $true)][datetime]$Deadline
    )

    while ([datetime]::UtcNow -lt $Deadline) {
        foreach ($url in $Urls) {
            try {
                $response = Invoke-WebRequest -Uri $url -Method Get -TimeoutSec 3 -UseBasicParsing -ErrorAction Stop
                if ([int]$response.StatusCode -eq 200) {
                    Write-Host ("  READY {0}: HTTP 200 ({1})" -f $Name, $url) -ForegroundColor Green
                    return
                }
            } catch {
                # The service may still be starting; retry until the shared deadline.
            }
        }
        Start-Sleep -Seconds 2
    }

    throw ("Timed out after {0}s waiting for {1} at {2} to return HTTP 200." -f $StartupTimeoutSeconds, $Name, ($Urls -join " or "))
}

function Start-ServiceWindow {
    param(
        [Parameter(Mandatory = $true)][string]$Title,
        [Parameter(Mandatory = $true)][string]$WorkingDirectory,
        [Parameter(Mandatory = $true)][string]$Command
    )

    $escapedTitle = $Title.Replace("'", "''")
    $escapedDir = $WorkingDirectory.Replace("'", "''")
    $fullCommand = "`$Host.UI.RawUI.WindowTitle = '$escapedTitle'; Set-Location -LiteralPath '$escapedDir'; $Command"

    return Start-Process -FilePath $ShellExe `
        -ArgumentList @("-NoExit", "-Command", $fullCommand) `
        -WorkingDirectory $WorkingDirectory `
        -PassThru
}

Write-Host "Starting Scam-Shield Co-Pilot local E2E demo stack..." -ForegroundColor Cyan
Stop-PortListeners -Ports $Ports

$aiProc = Start-ServiceWindow `
    -Title "Scam-Shield | ai-fastapi (:8000)" `
    -WorkingDirectory $AiDir `
    -Command "& '.\.venv\Scripts\uvicorn.exe' app.main:app --host 127.0.0.1 --port 8000"

$backendProc = Start-ServiceWindow `
    -Title "Scam-Shield | backend-go (:8080)" `
    -WorkingDirectory $BackendDir `
    -Command "`$env:AI_FASTAPI_URL='http://127.0.0.1:8000'; `$env:FRONTEND_ORIGIN='http://localhost:5173'; `$env:PORT='8080'; go run ./cmd/server"

$frontendProc = Start-ServiceWindow `
    -Title "Scam-Shield | frontend-liff (:5173)" `
    -WorkingDirectory $FrontendDir `
    -Command "npm run dev -- --host 127.0.0.1 --port 5173"

Write-Host "Waiting for all demo services to return HTTP 200..." -ForegroundColor Cyan
$readyDeadline = [datetime]::UtcNow.AddSeconds($StartupTimeoutSeconds)
Wait-ServiceReady -Name "ai-fastapi" -Urls @("http://127.0.0.1:8000/health") -Deadline $readyDeadline
Wait-ServiceReady -Name "backend-go" -Urls @("http://localhost:8080/health") -Deadline $readyDeadline
Wait-ServiceReady -Name "frontend-liff" -Urls @("http://localhost:5173", "http://127.0.0.1:5173") -Deadline $readyDeadline

Write-Host ""
Write-Host "All 3 demo services are ready:" -ForegroundColor Green
Write-Host ("  1) ai-fastapi    (PID {0}) -> http://127.0.0.1:8000" -f $aiProc.Id)
Write-Host ("  2) backend-go    (PID {0}) -> http://localhost:8080" -f $backendProc.Id)
Write-Host ("  3) frontend-liff (PID {0}) -> http://127.0.0.1:5173" -f $frontendProc.Id)
Write-Host ""
Write-Host "Demo & Health Check URLs:" -ForegroundColor Yellow
Write-Host "  Live Alerts Demo : http://localhost:5173/?tab=alerts"
Write-Host "  Backend Swagger  : http://localhost:8080/swagger/index.html"
Write-Host "  AI FastAPI Health: http://localhost:8000/health"
Write-Host ""
Write-Host "To stop all services:" -ForegroundColor DarkGray
Write-Host ("  Close the 3 PowerShell windows, or run: Stop-Process -Id {0},{1},{2}" -f $aiProc.Id, $backendProc.Id, $frontendProc.Id)
