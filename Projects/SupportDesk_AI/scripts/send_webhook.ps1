param(
    [string]$Url = "http://localhost:8080/webhooks/tickets",
    [string]$Secret = $env:WEBHOOK_SECRET,
    [string]$EventId = "evt_1001",
    [string]$Subject = "Charged twice this month",
    [string]$Body = "I see two payments on my card statement for the same invoice.",
    [string]$CustomerEmail = "customer@example.com"
)

if ([string]::IsNullOrWhiteSpace($Secret)) {
    if (Test-Path ".env") {
        $line = Get-Content ".env" | Where-Object { $_ -match "^WEBHOOK_SECRET=" } | Select-Object -First 1
        if ($line) {
            $Secret = ($line -split "=", 2)[1].Trim()
        }
    }
}

if ([string]::IsNullOrWhiteSpace($Secret)) {
    Write-Error "WEBHOOK_SECRET is required. Pass -Secret or set `$env:WEBHOOK_SECRET."
    exit 1
}

$payloadObj = @{
    event_id       = $EventId
    subject        = $Subject
    body           = $Body
    customer_email = $CustomerEmail
}
$rawBody = ($payloadObj | ConvertTo-Json -Compress)
$timestamp = [DateTimeOffset]::UtcNow.ToUnixTimeSeconds().ToString()
$signingInput = "$timestamp.$rawBody"

$hmac = New-Object System.Security.Cryptography.HMACSHA256
$hmac.Key = [System.Text.Encoding]::UTF8.GetBytes($Secret)
$hashBytes = $hmac.ComputeHash([System.Text.Encoding]::UTF8.GetBytes($signingInput))
$signature = -join ($hashBytes | ForEach-Object { $_.ToString("x2") })

$headers = @{
    "Content-Type"        = "application/json"
    "X-Webhook-Timestamp" = $timestamp
    "X-Webhook-Signature" = $signature
}

Write-Host "POST $Url (event_id=$EventId)"
$response = Invoke-WebRequest -Uri $Url -Method Post -Headers $headers -Body $rawBody -UseBasicParsing
Write-Host "Status: $($response.StatusCode)"
Write-Host "Body:   $($response.Content)"

