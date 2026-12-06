# End-to-end check of the running stack: create an API, release it, send records, read them back,
# run reports and save one, check the roles (a reporter and a viewer), check the data quality report, then edit the
# API, revoke its token and delete it, so nothing is left behind. Prints no passwords, tokens or record values.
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

# Reports over the same three records: A-1 (amount 186.705, customerEmail tagged), A-2 (amount 10),
# A-3 (amount 20, office Oulu). Only status codes and numbers are printed.
function Call($method, $uri, $body, $headers = $admin, $session = $null) {
  $extra = @{}
  if ($session) { $extra.WebSession = $session; $headers = @{ 'X-Nordveil' = '1' } }
  try {
    $r = Invoke-WebRequest -UseBasicParsing -Method $method -Uri $uri -Headers $headers -Body $body -ContentType 'application/json' @extra
    return @{ Code = [int]$r.StatusCode; Data = ($r.Content | ConvertFrom-Json) }
  } catch {
    if (-not $_.Exception.Response) { throw }
    return @{ Code = [int]$_.Exception.Response.StatusCode; Data = $null }
  }
}
function Report($body) { Call 'Post' "$core/api/reports/query" $body }
function Check($name, $ok, $detail) {
  if ($ok) { "ok    $name" } else { "FAIL  $name ($detail)"; $script:failed++ }
}

$sum = Report ('{"api":"' + $slug + '","measure":{"op":"sum","field":"amount"},"groupBy":null,"filters":[],"range":null,"chart":"number"}')
Check 'report: sum of amount is 216.71' ($sum.Code -eq 200 -and [double]$sum.Data.total.value -eq 216.71) "status $($sum.Code), total $($sum.Data.total.value)"

$byOrder = Report ('{"api":"' + $slug + '","measure":{"op":"count"},"groupBy":{"field":"orderId"},"filters":[],"range":null,"chart":"table"}')
Check 'report: count by orderId has 3 rows' ($byOrder.Code -eq 200 -and @($byOrder.Data.rows).Count -eq 3) "status $($byOrder.Code), rows $(@($byOrder.Data.rows).Count)"

$month = Report ('{"api":"' + $slug + '","tz":"Europe/Helsinki","measure":{"op":"count"},"groupBy":{"field":"$received","bucket":"month"},"filters":[],"range":null,"chart":"bar"}')
$monthCount = if (@($month.Data.rows).Count -eq 1) { $month.Data.rows[0].count } else { "rows $(@($month.Data.rows).Count)" }
Check 'report: count by month in Helsinki is one row of 3' ($month.Code -eq 200 -and $monthCount -eq 3) "status $($month.Code), $monthCount"

$filtered = Report ('{"api":"' + $slug + '","measure":{"op":"count"},"groupBy":null,"filters":[{"field":"amount","op":"gte","values":["15"]}],"range":null,"chart":"number"}')
Check 'report: amount gte 15 counts 2' ($filtered.Code -eq 200 -and $filtered.Data.total.count -eq 2) "status $($filtered.Code), count $($filtered.Data.total.count)"

$ranged = Report ('{"api":"' + $slug + '","measure":{"op":"count"},"groupBy":null,"filters":[],"range":{"field":"$received","from":"2000-01-01T00:00:00Z","to":null},"chart":"number"}')
Check 'report: range from 2000 counts 3' ($ranged.Code -eq 200 -and $ranged.Data.total.count -eq 3) "status $($ranged.Code), count $($ranged.Data.total.count)"

$tagged = Report ('{"api":"' + $slug + '","measure":{"op":"count"},"groupBy":{"field":"customerEmail"},"filters":[],"range":null,"chart":"table"}')
Check 'report: tagged group field excludes 1 record' ($tagged.Code -eq 200 -and $tagged.Data.excludedTagged -eq 1) "status $($tagged.Code), excluded $($tagged.Data.excludedTagged)"

$def = '{"api":"' + $slug + '","measure":{"op":"count"},"groupBy":null,"filters":[],"range":null,"chart":"number"}'
$saved = Call 'Post' "$core/api/reports" ('{"name":"smoke report","definition":' + $def + '}')
Check 'report: save returns 201' ($saved.Code -eq 201) "status $($saved.Code)"
$listedReports = @((Call 'Get' "$core/api/reports" $null).Data.reports | Where-Object { $_.id -eq $saved.Data.id })
Check 'report: saved report is listed' ($listedReports.Count -eq 1) "listed $($listedReports.Count)"
if ($saved.Code -eq 201) {
  $dash = '{"name":"smoke dashboard","definition":{"refreshSeconds":0,"tiles":[{"reportId":' + $saved.Data.id + ',"width":"half"}]}}'
  $made = Call 'Post' "$core/api/dashboards" $dash
  Check 'dashboard: create with the report returns 201' ($made.Code -eq 201) "status $($made.Code)"
  $listedDash = @((Call 'Get' "$core/api/dashboards" $null).Data.dashboards | Where-Object { $_.id -eq $made.Data.id })
  Check 'dashboard: created dashboard is listed' ($listedDash.Count -eq 1) "listed $($listedDash.Count)"
  if ($made.Code -eq 201) {
    Expect 'delete dashboard' 204 "$core/api/dashboards/$($made.Data.id)" $admin '' 'Delete'
  }
  Expect 'delete report' 204 "$core/api/reports/$($saved.Data.id)" $admin '' 'Delete'
}

# Roles: a reporter and a viewer, made with the admin token and signed in with a web session, which holds the
# cookie and is passed to Call. Passwords are random and never printed. Both users are deleted at the end, even when a
# check failed. A sign-in that is refused counts as a failed check.
$stamp = Get-Date -Format 'MMddHHmmss'
$roleUsers = @{ reporter = "smoke-reporter-$stamp"; viewer = "smoke-viewer-$stamp" }
$passwords = @{}
$rng = [System.Security.Cryptography.RandomNumberGenerator]::Create()
function New-Password {
  $alphabet = 'abcdefghijkmnopqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789'
  $bytes = New-Object byte[] 24
  $rng.GetBytes($bytes)
  -join ($bytes | ForEach-Object { $alphabet[$_ % $alphabet.Length] })
}
# Sign-In returns a web session (it holds the cookie; no Cookie header is built by hand), or $null when the
# sign-in is refused.
function Sign-In($username, $password) {
  $body = '{"username":"' + $username + '","password":"' + $password + '"}'
  try {
    Invoke-WebRequest -UseBasicParsing -Method Post -Uri "$core/api/auth/login" -Headers @{ 'X-Nordveil' = '1' } -Body $body -ContentType 'application/json' -SessionVariable session | Out-Null
  } catch { return $null }
  $session
}

$roleReportId = $null
try {
  foreach ($role in 'reporter', 'viewer') {
    $passwords[$role] = New-Password
    $body = '{"username":"' + $roleUsers[$role] + '","password":"' + $passwords[$role] + '","role":"' + $role + '"}'
    Expect "create $role user" 201 "$core/api/users" $admin $body
  }
  $rep = Sign-In $roleUsers.reporter $passwords.reporter
  $view = Sign-In $roleUsers.viewer $passwords.viewer
  Check 'reporter signs in' ($null -ne $rep) 'sign-in refused'
  Check 'viewer signs in' ($null -ne $view) 'sign-in refused'

  $users = Call 'Get' "$core/api/users" $null $null $rep
  Check 'reporter cannot list users (403)' ($users.Code -eq 403) "status $($users.Code)"
  $roleToken = Call 'Post' "$core/api/apis/$slug/tokens" '{"label":"role check"}' $null $rep
  Check 'reporter cannot create a client token (403)' ($roleToken.Code -eq 403) "status $($roleToken.Code)"

  $def = '{"api":"' + $slug + '","measure":{"op":"count"},"groupBy":null,"filters":[],"range":null,"chart":"number"}'
  $adHoc = Call 'Post' "$core/api/reports/query" $def $null $rep
  Check 'reporter runs an ad hoc query (200)' ($adHoc.Code -eq 200) "status $($adHoc.Code)"
  $viewAdHoc = Call 'Post' "$core/api/reports/query" $def $null $view
  Check 'viewer cannot run an ad hoc query (403)' ($viewAdHoc.Code -eq 403) "status $($viewAdHoc.Code)"

  $made = Call 'Post' "$core/api/reports" ('{"name":"role smoke report","definition":' + $def + '}') $admin
  if ($made.Code -eq 201) { $roleReportId = $made.Data.id }
  Check 'admin saves a report for the roles check' ($made.Code -eq 201) "status $($made.Code)"
  $run = Call 'Post' "$core/api/reports/$roleReportId/run" '{}' $null $view
  Check 'viewer runs the saved report (200, empty sample)' ($run.Code -eq 200 -and @($run.Data.sample).Count -eq 0) "status $($run.Code)"
  $dash = Call 'Post' "$core/api/dashboards" '{"name":"role smoke dashboard","definition":{"refreshSeconds":0,"tiles":[]}}' $null $view
  Check 'viewer cannot create a dashboard (403)' ($dash.Code -eq 403) "status $($dash.Code)"
} finally {
  if ($roleReportId) { Expect 'delete role report' 204 "$core/api/reports/$roleReportId" $admin '' 'Delete' }
  foreach ($role in 'reporter', 'viewer') {
    $found = @((Invoke-RestMethod -Uri "$core/api/users" -Headers $admin).users | Where-Object { $_.username -eq $roleUsers[$role] })
    if ($found.Count -eq 1) { Expect "delete $role user" 204 "$core/api/users/$($found[0].id)" $admin '' 'Delete' }
    else { Check "delete $role user" $false "found $($found.Count)" }
  }
}

# Data quality: one more record, with an undeclared field that holds an e-mail address. Over all time the report
# counts four records; customerEmail is anonymized in one of them (A-1), and contact holds an untagged e-mail address.
Expect 'record with an undeclared e-mail' 202 $ingest $client '{"orderId":"A-7","amount":5,"contact":"test.person@example.com"}'
$quality = Call 'Get' "$core/api/apis/$slug/quality?days=0" $null
$customer = @($quality.Data.fields | Where-Object { $_.name -eq 'customerEmail' })
$contact = @($quality.Data.fields | Where-Object { $_.name -eq 'contact' })
Check 'quality: 4 records, customerEmail anonymized in 1' ($quality.Code -eq 200 -and $quality.Data.records -eq 4 -and $customer.Count -eq 1 -and $customer[0].anonymized -eq 1) "status $($quality.Code), records $($quality.Data.records)"
Check 'quality: contact has 1 possible e-mail address' ($contact.Count -eq 1 -and $contact[0].pii.email -eq 1) "found $($contact.Count) fields named contact"
Check 'quality: personal data check fails' ($quality.Data.privacy -eq 'fail') "privacy $($quality.Data.privacy)"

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
