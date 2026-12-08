[CmdletBinding()]
param(
    [string]$BaseUrl = "http://localhost:8080",
    [string]$GuardianPhone = "0815551111",
    [string]$CallerId = "0815552222",
    [int]$DelaySeconds = 2
)

$ErrorActionPreference = "Stop"
$BaseUrl = $BaseUrl.TrimEnd("/")
$DirectMode = $PSBoundParameters.ContainsKey('CallerId') -and -not $PSBoundParameters.ContainsKey('GuardianPhone')

function Invoke-JsonPost {
    param(
        [Parameter(Mandatory = $true)][string]$Path,
        [Parameter(Mandatory = $true)][object]$Payload,
        [hashtable]$Headers = @{}
    )

    $json = ConvertTo-Json -InputObject $Payload -Depth 8 -Compress
    $body = [System.Text.Encoding]::UTF8.GetBytes($json)
    return Invoke-RestMethod -Uri "$BaseUrl$Path" -Method Post `
        -ContentType "application/json; charset=utf-8" -Headers $Headers -Body $body
}

if (-not $DirectMode) {
    # Bootstrap a local development Guardian and register the inbound caller ID.
    $otpRequest = Invoke-JsonPost -Path "/v1/auth/otp/request" -Payload @{ phone = $GuardianPhone }
    if ([string]::IsNullOrWhiteSpace($otpRequest.dev_otp)) {
        throw "The backend did not return dev_otp; this demo script requires local memory-mode authentication."
    }
    $auth = Invoke-JsonPost -Path "/v1/auth/otp/verify" -Payload @{
        phone = $GuardianPhone
        otp   = $otpRequest.dev_otp
    }
    if ([string]::IsNullOrWhiteSpace($auth.token)) {
        throw "OTP verification did not return an auth token."
    }

    $headers = @{ Authorization = "Bearer $($auth.token)" }
    $null = Invoke-JsonPost -Path "/v1/guardian/seniors/phones" -Headers $headers -Payload @{
        phone_number = $CallerId
        senior_name  = "Demo Guardian"
    }
}

# /v1/sip/inbound accepts caller_id and returns the call_id used by utterance scoring.
try {
    $call = Invoke-JsonPost -Path "/v1/sip/inbound" -Payload @{ caller_id = $CallerId }
} catch {
    if ($DirectMode) {
        throw "The caller ID '$CallerId' could not be admitted. Register that phone in the browser first, or omit -CallerId to auto-bootstrap a demo Guardian. Backend response: $($_.Exception.Message)"
    }
    throw
}
if ($call.status -ne "ACTIVE" -or [string]::IsNullOrWhiteSpace($call.call_id)) {
    if ($DirectMode) {
        throw "The caller ID '$CallerId' is not admitted/active. Register that phone in the browser first, or omit -CallerId to auto-bootstrap a demo Guardian. Response: $(ConvertTo-Json -InputObject $call -Compress)"
    }
    throw "Inbound call was not admitted: $(ConvertTo-Json -InputObject $call -Compress)"
}

$utterances = @(
    "พัสดุตกค้าง",
    "บัญชีถูกอายัด",
    "กรุณากดลิงก์เพื่อยืนยันตัวตน ติดต่อ 081-234-5678"
)
$results = @()
for ($utteranceIndex = 0; $utteranceIndex -lt $utterances.Count; $utteranceIndex++) {
    $utterance = $utterances[$utteranceIndex]
    # These fields match handler.SIPUtteranceRequest in the generated Swagger spec.
    $results += Invoke-JsonPost -Path "/v1/sip/utterance" -Payload @{
        call_id      = $call.call_id
        utterance    = $utterance
        duration_sec = 10
    }
    if ($DelaySeconds -gt 0 -and $utteranceIndex -lt ($utterances.Count - 1)) {
        Start-Sleep -Seconds $DelaySeconds
    }
}

foreach ($result in $results) {
    [pscustomobject]@{
        call_id          = $result.call_id
        risk_score       = $result.risk_score
        risk_tier        = $result.risk_tier
        masked_utterance = $result.masked_utterance
    } | Format-List
}

$mediumIndex = -1
$escalationIndex = -1
for ($i = 0; $i -lt $results.Count; $i++) {
    if ($mediumIndex -lt 0 -and $results[$i].risk_tier -eq "MEDIUM") { $mediumIndex = $i }
    if ($escalationIndex -lt 0 -and $results[$i].risk_tier -in @("HIGH", "CRITICAL")) { $escalationIndex = $i }
}
if ($mediumIndex -lt 0 -or $escalationIndex -le $mediumIndex) {
    throw "Expected the demo call to transition from MEDIUM to HIGH or CRITICAL."
}
if (@($results | Where-Object { $_.risk_score -gt 0 }).Count -eq 0) {
    throw "Expected a non-zero risk_score."
}
if ($results[$escalationIndex].masked_utterance -notmatch "\[MASKED_PHONE\]") {
    throw "Expected the escalated utterance to include a masked phone number."
}

Write-Host "Observed risk transition: MEDIUM -> $(($results | Where-Object { $_.risk_tier -in @('HIGH', 'CRITICAL') } | Select-Object -First 1).risk_tier)" -ForegroundColor Green
