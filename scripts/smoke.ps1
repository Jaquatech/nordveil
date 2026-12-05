# End-to-end check of the running stack: create an API, release it, send records, read them back.
# Prints no passwords or tokens.
$ErrorActionPreference = 'Stop'
$core = 'http://127.0.0.1:8481'
$agent = 'http://127.0.0.1:8480'
$line = Get-Content (Join-Path $PSScriptRoot '..\deploy\.env') | Where-Object { $_ -like 'ADMIN_TOKEN=*' }
$admin = @{ Authorization = "Bearer $($line.Split('=', 2)[1])" }
$slug = "sales-$(Get-Date -Format 'MMddHHmmss')"
$failed = 0

function Expect($name, $status, $uri, $headers, $body) {
  try { $code = (Invoke-WebRequest -UseBasicParsing -Method Post -Uri $uri -Headers $headers -Body $body -ContentType 'application/json').StatusCode }
  catch { if (-not $_.Exception.Response) { throw }; $code = [int]$_.Exception.Response.StatusCode }
  if ($code -eq $status) { "ok    $name ($code)" } else { "FAIL  $name (got $code, expected $status)"; $script:failed++ }
}

$api = '{"slug":"' + $slug + '","name":"Sales smoke test","fields":[' +
  '{"name":"orderId","type":"string","required":true,"reportable":true},' +
  '{"name":"amount","type":"number","required":true,"reportable":true},' +
  '{"name":"customerEmail","type":"string","required":false,"reportable":true}]}'
Expect 'create API' 201 "$core/api/apis" $admin $api
Expect 'release API' 200 "$core/api/apis/$slug/release" $admin ''
$token = (Invoke-RestMethod -Method Post -Uri "$core/api/apis/$slug/tokens" -Headers $admin -Body '{"label":"smoke"}' -ContentType 'application/json').token
$client = @{ Authorization = "Bearer $token" }
Start-Sleep 7   # the agent reads releases every 5 s

$ingest = "$agent/v1/ingest/$slug"
Expect 'single record' 202 $ingest $client '{"orderId":"A-1","amount":186.7,"customerEmail":"<EMAIL_1>","campaign":"winter"}'
Expect 'batch of two' 202 $ingest $client '[{"orderId":"A-2","amount":10},{"orderId":"A-3","amount":20,"office":"Oulu"}]'
Expect 'missing required field' 400 $ingest $client '{"orderId":"A-4"}'
Expect 'wrong token' 401 $ingest @{ Authorization = 'Bearer wrong' } '{"orderId":"A-5","amount":1}'

$records = (Invoke-RestMethod -Uri "$core/api/apis/$slug/records" -Headers $admin).records
$tagged = @($records | Where-Object { $_.taggedFields -contains 'customerEmail' }).Count
if (@($records).Count -eq 3 -and $tagged -eq 1) { 'ok    3 records stored, 1 with a tagged field' }
else { "FAIL  stored $(@($records).Count) records, $tagged tagged"; $failed++ }
if ($failed) { "$failed check(s) failed"; exit 1 }
'all checks passed'
