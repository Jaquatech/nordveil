# End-to-end check of the running stack: create an API, release it, send records, read them back,
# then edit it, revoke its token and delete it, so nothing is left behind.
# Prints no passwords or tokens.
$ErrorActionPreference = 'Stop'
$core = 'http://127.0.0.1:6100'
$agent = 'http://127.0.0.1:6101'
$line = Get-Content (Join-Path $PSScriptRoot '..\deploy\.env') | Where-Object { $_ -like 'ADMIN_TOKEN=*' }
$admin = @{ Authorization = "Bearer $($line.Split('=', 2)[1])" }
$slug = "sales-$(Get-Date -Format 'MMddHHmmss')"
$failed = 0

function Expect($name, $status, $uri, $headers, $body, $method = 'Post') {
  try { $code = (Invoke-WebRequest -UseBasicParsing -Method $method -Uri $uri -Headers $headers -Body $body -ContentType 'application/json').StatusCode }
  catch { if (-not $_.Exception.Response) { throw }; $code = [int]$_.Exception.Response.StatusCode }
  if ($code -eq $status) { "ok    $name ($code)" } else { "FAIL  $name (got $code, expected $status)"; $script:failed++ }
}

$api = '{"slug":"' + $slug + '","name":"Sales smoke test","fields":[' +
  '{"name":"orderId","type":"string","required":true,"reportable":true},' +
  '{"name":"amount","type":"decimal","decimals":2,"required":true,"reportable":true},' +
  '{"name":"customerEmail","type":"string","required":false,"reportable":true}]}'
Expect 'create API' 201 "$core/api/apis" $admin $api
Expect 'release API' 200 "$core/api/apis/$slug/release" $admin ''
$token = (Invoke-RestMethod -Method Post -Uri "$core/api/apis/$slug/tokens" -Headers $admin -Body '{"label":"smoke"}' -ContentType 'application/json').token
$client = @{ Authorization = "Bearer $token" }
Start-Sleep 7   # the agent reads releases every 5 s

$ingest = "$agent/v1/ingest/$slug"
Expect 'single record' 202 $ingest $client '{"orderId":"A-1","amount":186.705,"customerEmail":"<EMAIL_1>","campaign":"winter"}'
Expect 'batch of two' 202 $ingest $client '[{"orderId":"A-2","amount":10},{"orderId":"A-3","amount":20,"office":"Oulu"}]'
Expect 'missing required field' 400 $ingest $client '{"orderId":"A-4"}'
Expect 'wrong token' 401 $ingest @{ Authorization = 'Bearer wrong' } '{"orderId":"A-5","amount":1}'

$records = (Invoke-RestMethod -Uri "$core/api/apis/$slug/records" -Headers $admin).records
$tagged = @($records | Where-Object { $_.taggedFields -contains 'customerEmail' }).Count
if (@($records).Count -eq 3 -and $tagged -eq 1) { 'ok    3 records stored, 1 with a tagged field' }
else { "FAIL  stored $(@($records).Count) records, $tagged tagged"; $failed++ }

# A decimal keeps the extra digit: 186.705 has more decimals than the field declares, and it is stored as sent.
$first = @($records | Where-Object { $_.data.orderId -eq 'A-1' })
if ($first.Count -eq 1 -and [double]$first[0].data.amount -eq 186.705) { 'ok    decimal stored as sent (186.705)' }
else { 'FAIL  decimal value not stored as sent'; $failed++ }

$edit = '{"name":"Sales smoke test","fields":[' +
  '{"name":"orderId","type":"string","required":true,"reportable":true},' +
  '{"name":"amount","type":"decimal","decimals":2,"required":true,"reportable":true},' +
  '{"name":"customerEmail","type":"string","required":false,"reportable":true},' +
  '{"name":"notes","type":"string","required":false,"reportable":true}]}'
Expect 'edit API' 200 "$core/api/apis/$slug" $admin $edit 'Put'
$listed = @((Invoke-RestMethod -Uri "$core/api/apis" -Headers $admin).apis | Where-Object { $_.slug -eq $slug })
if ($listed.Count -eq 1 -and $listed[0].unreleasedChanges) { 'ok    list shows unreleased changes' }
else { 'FAIL  list does not show unreleased changes'; $failed++ }

$tokens = @((Invoke-RestMethod -Uri "$core/api/apis/$slug/tokens" -Headers $admin).tokens)
if ($tokens.Count -eq 1) { 'ok    1 client token listed' }
else { "FAIL  $($tokens.Count) client tokens listed, expected 1"; $failed++ }
Expect 'revoke token' 204 "$core/api/apis/$slug/tokens/$($tokens[0].id)" $admin '' 'Delete'
Start-Sleep 7   # the agent reads releases every 5 s
Expect 'revoked token rejected' 401 $ingest $client '{"orderId":"A-6","amount":1}'

Expect 'delete API' 204 "$core/api/apis/$slug" $admin '' 'Delete'
Expect 'read records after delete' 200 "$core/api/apis/$slug/records" $admin $null 'Get'
$left = @((Invoke-RestMethod -Uri "$core/api/apis/$slug/records" -Headers $admin).records)
if ($left.Count -eq 0) { 'ok    no records left after delete' }
else { "FAIL  $($left.Count) records left after delete"; $failed++ }
$still = @((Invoke-RestMethod -Uri "$core/api/apis" -Headers $admin).apis | Where-Object { $_.slug -eq $slug })
if ($still.Count -eq 0) { 'ok    API no longer listed' }
else { 'FAIL  API still listed after delete'; $failed++ }

if ($failed) { "$failed check(s) failed"; exit 1 }
'all checks passed'
