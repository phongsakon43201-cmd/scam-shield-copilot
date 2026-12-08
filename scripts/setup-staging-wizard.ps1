$ErrorActionPreference = 'Stop'

Write-Host 'Scam-Shield 14-day staging setup' -ForegroundColor Cyan
Write-Host 'This wizard guides you through Render. Enter secret values in the Render dashboard only; this script does not collect or save them.'
Write-Host ''

$openDashboard = Read-Host 'Open the Render dashboard now? [Y/n]'
if ($openDashboard -notmatch '^(n|no)$') {
    Start-Process 'https://dashboard.render.com/'
}

$stages = @(
    @{
        Service = 'scam-shield-ai'
        Variables = @('BOTNOI_API_TOKEN')
    },
    @{
        Service = 'scam-shield-api'
        Variables = @('STRIPE_SECRET_KEY', 'STRIPE_WEBHOOK_SECRET', 'MONGO_URI', 'REDIS_ADDR')
    },
    @{
        Service = 'scam-shield-liff'
        Variables = @('VITE_LIFF_ID')
    }
)

foreach ($stage in $stages) {
    Write-Host ''
    Write-Host "Service: $($stage.Service)" -ForegroundColor Yellow
    Write-Host 'In Render, open this service, go to Environment, and add or update:'
    foreach ($variable in $stage.Variables) {
        Write-Host "  - $variable"
    }
    [void](Read-Host 'Press Enter after saving these values in Render')
}

Write-Host ''
Write-Host 'Confirm each service redeployed successfully, then follow docs/operations/STAGING_14DAY_PILOT_CHECKLIST.md.' -ForegroundColor Green
