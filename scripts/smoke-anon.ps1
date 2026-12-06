# End-to-end check of the anonymization check (not part of smoke.ps1): create an API with two string fields, send
# nine records that cover every case, run the check, list the failed messages, save the results, and run a template.
# Signs in as the admin with a web session (ADMIN_USER and ADMIN_PASSWORD from deploy\.env). Prints no passwords,
# tokens or record values. The saved results, the template and the API are deleted at the end, even after a failure.
# A second part uses its own API for the HysHys rules: the catalogue, expected tag types (wrongLabel), tag labels
# (also one outside the catalogue) and possible leaks (a plain personal ID and a plain email), with exact counts.
$ErrorActionPreference = 'Stop'
$core = 'http://127.0.0.1:6100'
$agent = 'http://127.0.0.1:6101'
$envFile = Get-Content (Join-Path $PSScriptRoot '..\deploy\.env')
function EnvValue($name) { ($envFile | Where-Object { $_ -like "$name=*" } | Select-Object -First 1).Split('=', 2)[1] }
$slug = "anon-$(Get-Date -Format 'MMddHHmmss')"
$failed = 0
$headers = @{ 'X-Nordveil' = '1' }
$runIds = @()
$templateId = $null
$apiCreated = $false
$slug2 = "hys-$(Get-Date -Format 'MMddHHmmss')"
$api2Created = $false

function Check($name, $ok, $detail) {
  if ($ok) { "ok    $name" } else { "FAIL  $name ($detail)"; $script:failed++ }
}

# Call sends a request with the admin session and returns the status code and the decoded body.
function Call($method, $path, $body) {
  try {
    $r = Invoke-WebRequest -UseBasicParsing -Method $method -Uri "$core$path" -Headers $headers -WebSession $script:session `
      -Body $body -ContentType 'application/json'
    $data = $null
    if ($r.Content) { $data = $r.Content | ConvertFrom-Json }
    return @{ Code = [int]$r.StatusCode; Data = $data }
  } catch {
    if (-not $_.Exception.Response) { throw }
    return @{ Code = [int]$_.Exception.Response.StatusCode; Data = $null }
  }
}

function Counts($c) { "$($c.ok)/$($c.partial)/$($c.failed)/$($c.missing)" }

try {
  # Sign in. -SessionVariable keeps the cookie; no Cookie header is built by hand.
  $login = '{"username":"' + (EnvValue 'ADMIN_USER') + '","password":"' + (EnvValue 'ADMIN_PASSWORD') + '"}'
  $r = Invoke-WebRequest -UseBasicParsing -Method Post -Uri "$core/api/auth/login" -Headers $headers -Body $login `
    -ContentType 'application/json' -SessionVariable session
  Check 'admin sign-in' ($r.StatusCode -eq 200) "status $($r.StatusCode)"

  $api = '{"slug":"' + $slug + '","name":"Anon smoke test","fields":[' +
    '{"name":"email","type":"string","required":false,"reportable":false},' +
    '{"name":"name","type":"string","required":false,"reportable":false}]}'
  $made = Call 'Post' '/api/apis' $api
  $apiCreated = ($made.Code -eq 201)
  Check 'create API' $apiCreated "status $($made.Code)"
  Check 'release API' ((Call 'Post' "/api/apis/$slug/release" '').Code -eq 200) 'release failed'
  $token = (Call 'Post' "/api/apis/$slug/tokens" '{"label":"smoke"}').Data.token
  $client = @{ Authorization = "Bearer $token" }
  Start-Sleep 7   # the agent reads releases every 5 s

  # The cases, as (email, name) -> record status. Codes per field: missing (absent, null, empty), ok (only tags),
  # partial (tag plus text), failed (no tag).
  #  1 both tagged                       email ok,      name ok       -> ok
  #  2 email tagged, name tag and text   email ok,      name partial  -> partial
  #  3 email plain                       email failed,  name missing  -> failed
  #  4 both absent (other field only)    email missing, name missing  -> missing
  #  5 email empty string                email missing, name missing  -> missing
  #  6 escaped tag in email              email ok,      name missing  -> partial
  #  7 name null                         email ok,      name missing  -> partial
  #  8 batch of two, both tagged         email ok,      name ok       -> ok, ok
  $bodies = @(
    '{"email":"<EMAIL_1>","name":"<NAME_1>"}',
    '{"email":"<EMAIL_2>","name":"<NAME_1> Smith"}',
    '{"email":"plain-value@example.test"}',
    '{"note":"nothing to check"}',
    '{"email":""}',
    '{"email":"<EMAIL_1>"}',
    '{"email":"<EMAIL_3>","name":null}',
    '[{"email":"<EMAIL_4>","name":"<NAME_2>"},{"email":"<EMAIL_5>","name":"<NAME_3>"}]'
  )
  $sent = 0
  foreach ($body in $bodies) {
    $res = Invoke-WebRequest -UseBasicParsing -Method Post -Uri "$agent/v1/ingest/$slug" -Headers $client -Body $body -ContentType 'application/json'
    if ($res.StatusCode -eq 202) { $sent++ }
  }
  Check 'ingest 8 cases (9 records)' ($sent -eq 8) "accepted $sent"
  # A run cuts its upper bound to the whole second and counts received_at < to,
  # so records ingested in the current second would not be counted yet.
  Start-Sleep 2

  $expectedTotal = 9
  $expectedRecords = '3/3/1/2'   # ok/partial/failed/missing
  $expectedEmail = '6/0/1/2'
  $expectedName = '3/1/0/5'
  $def = '{"api":"' + $slug + '","fields":["email","name"],"range":null,"bucket":"auto","tz":"Europe/Helsinki"}'
  $run = Call 'Post' '/api/anon/run' $def
  Check 'run: status 200' ($run.Code -eq 200) "status $($run.Code)"
  if ($run.Code -eq 200) {
    $d = $run.Data
    Check "run: total is $expectedTotal" ($d.total -eq $expectedTotal) "total $($d.total)"
    Check "run: record statuses ok/partial/failed/missing are $expectedRecords" ((Counts $d.records) -eq $expectedRecords) (Counts $d.records)
    $email = @($d.fields | Where-Object { $_.name -eq 'email' })[0]
    $name = @($d.fields | Where-Object { $_.name -eq 'name' })[0]
    Check "run: email counts are $expectedEmail" ((Counts $email) -eq $expectedEmail) (Counts $email)
    Check "run: name counts are $expectedName" ((Counts $name) -eq $expectedName) (Counts $name)
    $seriesTotal = 0
    $seriesFailed = 0
    foreach ($b in $d.series) { $seriesTotal += $b.total; $seriesFailed += $b.records.failed }
    Check 'run: series totals add up to the total' ($seriesTotal -eq $d.total -and $seriesFailed -eq $d.records.failed) "series $seriesTotal, failed $seriesFailed"
    Check 'run: the range is resolved to a to time' ($null -ne $d.definition.range.to) 'no to'

    $recBody = '{"definition":' + ($d.definition | ConvertTo-Json -Depth 6 -Compress) + ',"status":"failed","limit":50,"offset":0}'
    $rec = Call 'Post' '/api/anon/records' $recBody
    Check 'records: one failed message, with its plain value in data' `
      ($rec.Code -eq 200 -and $rec.Data.total -eq 1 -and $rec.Data.records[0].data.email -eq 'plain-value@example.test') "status $($rec.Code)"
    $byField = '{"definition":' + ($d.definition | ConvertTo-Json -Depth 6 -Compress) + ',"status":"partial","field":"name","limit":50,"offset":0}'
    $rec2 = Call 'Post' '/api/anon/records' $byField
    Check 'records: one message with a partly anonymized name' ($rec2.Code -eq 200 -and $rec2.Data.total -eq 1) "status $($rec2.Code)"

    $save = Call 'Post' '/api/anon/runs' ('{"name":"smoke result","definition":' + ($d.definition | ConvertTo-Json -Depth 6 -Compress) + '}')
    Check 'save results: 201' ($save.Code -eq 201) "status $($save.Code)"
    if ($save.Code -eq 201) {
      $runIds += $save.Data.id
      $listed = @((Call 'Get' '/api/anon/runs' $null).Data.results | Where-Object { $_.id -eq $save.Data.id })
      Check 'save results: listed with the same counts' ($listed.Count -eq 1 -and $listed[0].total -eq $expectedTotal -and (Counts $listed[0].records) -eq $expectedRecords) "listed $($listed.Count)"
      $one = Call 'Get' "/api/anon/runs/$($save.Data.id)" $null
      Check 'save results: opens with a series' ($one.Code -eq 200 -and @($one.Data.result.series).Count -ge 1) "status $($one.Code)"
    }
  }

  # A template: create, run by id with the same API as the override, delete.
  $tpl = Call 'Post' '/api/anon/templates' ('{"name":"smoke template","definition":' + $def + '}')
  Check 'template: create 201' ($tpl.Code -eq 201) "status $($tpl.Code)"
  if ($tpl.Code -eq 201) {
    $templateId = $tpl.Data.id
    $byTemplate = Call 'Post' '/api/anon/run' ('{"templateId":' + $templateId + ',"api":"' + $slug + '"}')
    Check 'template: run by id gives the same total and statuses' `
      ($byTemplate.Code -eq 200 -and $byTemplate.Data.total -eq $expectedTotal -and (Counts $byTemplate.Data.records) -eq $expectedRecords) "status $($byTemplate.Code)"
  }

  # HysHys rules: the catalogue, expected tag types, tag labels and possible leaks. Own API, so the counts above stay.
  $cat = Call 'Get' '/api/anon/labels' $null
  Check 'labels: 200 with 29 labels including EMAIL and HETU' `
    ($cat.Code -eq 200 -and @($cat.Data.labels).Count -eq 29 -and @($cat.Data.labels | Where-Object { $_.label -eq 'EMAIL' }).Count -eq 1 -and
     @($cat.Data.labels | Where-Object { $_.label -eq 'HETU' }).Count -eq 1 -and $cat.Data.source -like 'HysHys*') "status $($cat.Code)"

  $api2 = '{"slug":"' + $slug2 + '","name":"Anon HysHys smoke test","fields":[' +
    '{"name":"email","type":"string","required":false,"reportable":false},' +
    '{"name":"id_code","type":"string","required":false,"reportable":false},' +
    '{"name":"contact","type":"string","required":false,"reportable":false},' +
    '{"name":"tagx","type":"string","required":false,"reportable":false}]}'
  $made2 = Call 'Post' '/api/apis' $api2
  $api2Created = ($made2.Code -eq 201)
  Check 'hyshys: create API' $api2Created "status $($made2.Code)"
  Check 'hyshys: release API' ((Call 'Post' "/api/apis/$slug2/release" '').Code -eq 200) 'release failed'
  $token2 = (Call 'Post' "/api/apis/$slug2/tokens" '{"label":"smoke"}').Data.token
  $client2 = @{ Authorization = "Bearer $token2" }
  Start-Sleep 7
  # One record per case, each with one field:
  #  1 email <EMAIL_1>                   email ok (expected EMAIL)
  #  2 email <NAME_1>                    email partial, wrongLabel
  #  3 id_code 131052-308T               failed, leak HETU (checked)
  #  4 contact plain email               failed, leak EMAIL
  #  5 tagx <FOO_BAR_1>                  ok, label not in the catalogue
  $hys = @(
    '{"email":"<EMAIL_1>"}',
    '{"email":"<NAME_1>"}',
    '{"id_code":"131052-308T"}',
    '{"contact":"anna.virtanen@example.test"}',
    '{"tagx":"<FOO_BAR_1>"}'
  )
  $sent2 = 0
  foreach ($body in $hys) {
    $res = Invoke-WebRequest -UseBasicParsing -Method Post -Uri "$agent/v1/ingest/$slug2" -Headers $client2 -Body $body -ContentType 'application/json'
    if ($res.StatusCode -eq 202) { $sent2++ }
  }
  Check 'hyshys: ingest 5 records' ($sent2 -eq 5) "accepted $sent2"
  Start-Sleep 2

  $bad = Call 'Post' '/api/anon/run' ('{"api":"' + $slug2 + '","fields":["email"],"range":null,"bucket":"auto","tz":"UTC","expect":{"email":["FOO"]}}')
  Check 'hyshys: an unknown expected label is 400' ($bad.Code -eq 400) "status $($bad.Code)"
  $notChosen = Call 'Post' '/api/anon/run' ('{"api":"' + $slug2 + '","fields":["email"],"range":null,"bucket":"auto","tz":"UTC","expect":{"tagx":["EMAIL"]}}')
  Check 'hyshys: expect for a field that is not chosen is 400' ($notChosen.Code -eq 400) "status $($notChosen.Code)"

  $def2 = '{"api":"' + $slug2 + '","fields":["email","id_code","contact","tagx"],"range":null,"bucket":"auto","tz":"UTC","expect":{"email":["EMAIL"]}}'
  $run2 = Call 'Post' '/api/anon/run' $def2
  Check 'hyshys run: status 200' ($run2.Code -eq 200) "status $($run2.Code)"
  if ($run2.Code -eq 200) {
    $d2 = $run2.Data
    $f = @{}
    foreach ($x in $d2.fields) { $f[$x.name] = $x }
    Check 'hyshys run: total 5, record statuses ok/partial/failed/missing are 0/3/2/0' ($d2.total -eq 5 -and (Counts $d2.records) -eq '0/3/2/0') "total $($d2.total) $(Counts $d2.records)"
    Check 'hyshys run: email counts 1/1/0/3 and wrongLabel 1' ((Counts $f['email']) -eq '1/1/0/3' -and $f['email'].wrongLabel -eq 1) "$(Counts $f['email']) wrong $($f['email'].wrongLabel)"
    Check 'hyshys run: other fields have wrongLabel 0' ($f['id_code'].wrongLabel -eq 0 -and $f['contact'].wrongLabel -eq 0 -and $f['tagx'].wrongLabel -eq 0) 'wrongLabel not 0'
    $emailLabels = @($f['email'].labels | ForEach-Object { "$($_.label)=$($_.messages)/$($_.known)" }) -join ','
    Check 'hyshys run: email labels EMAIL=1 and NAME=1, both known' ($emailLabels -eq 'EMAIL=1/True,NAME=1/True') $emailLabels
    $tagxLabels = @($f['tagx'].labels | ForEach-Object { "$($_.label)=$($_.messages)/$($_.known)" }) -join ','
    Check 'hyshys run: tagx has FOO_BAR=1 with known false' ($tagxLabels -eq 'FOO_BAR=1/False') $tagxLabels
    $hetuLeak = @($f['id_code'].leaks | Where-Object { $_.label -eq 'HETU' })
    Check 'hyshys run: id_code leaks contain HETU=1' ($hetuLeak.Count -eq 1 -and $hetuLeak[0].messages -eq 1) "leaks $(@($f['id_code'].leaks).Count)"
    $mailLeaks = @($f['contact'].leaks | ForEach-Object { "$($_.label)=$($_.messages)" }) -join ','
    Check 'hyshys run: contact leaks are EMAIL=1' ($mailLeaks -eq 'EMAIL=1') $mailLeaks
    Check 'hyshys run: anonymized values have no leaks' (@($f['email'].leaks).Count -eq 0 -and @($f['tagx'].leaks).Count -eq 0) 'leaks found in ok values'
    Check 'hyshys run: the definition keeps expect' ((@($d2.definition.expect.email) -join ',') -eq 'EMAIL') 'expect lost'

    $defJson = $d2.definition | ConvertTo-Json -Depth 6 -Compress
    $recHetu = Call 'Post' '/api/anon/records' ('{"definition":' + $defJson + ',"status":"failed","field":"id_code","limit":50,"offset":0}')
    $detected = @()
    if ($recHetu.Code -eq 200 -and $recHetu.Data.total -eq 1) { $detected = @($recHetu.Data.records[0].fields.id_code.detected | Where-Object { $_.label -eq 'HETU' }) }
    Check 'hyshys records: the failed id_code message has detected HETU, checked true' `
      ($recHetu.Code -eq 200 -and $recHetu.Data.total -eq 1 -and $detected.Count -eq 1 -and $detected[0].checked -eq $true) "status $($recHetu.Code)"
    $recName = Call 'Post' '/api/anon/records' ('{"definition":' + $defJson + ',"status":"partial","field":"email","limit":50,"offset":0}')
    Check 'hyshys records: the unexpected tag message lists its label NAME' `
      ($recName.Code -eq 200 -and $recName.Data.total -eq 1 -and (@($recName.Data.records[0].fields.email.labels) -join ',') -eq 'NAME') "status $($recName.Code)"
    $recMail = Call 'Post' '/api/anon/records' ('{"definition":' + $defJson + ',"status":"failed","field":"contact","limit":50,"offset":0}')
    $mailHit = @()
    if ($recMail.Code -eq 200 -and $recMail.Data.total -eq 1) { $mailHit = @($recMail.Data.records[0].fields.contact.detected | Where-Object { $_.label -eq 'EMAIL' }) }
    Check 'hyshys records: the plain email message has detected EMAIL' ($mailHit.Count -eq 1 -and $mailHit[0].checked -eq $true) "status $($recMail.Code)"
  }
} catch {
  "FAIL  unexpected error: $($_.Exception.Message)"
  $failed++
} finally {
  # Clean up, also after a failed step. Each delete is tried on its own.
  foreach ($id in $runIds) {
    try { Check 'delete saved result' ((Call 'Delete' "/api/anon/runs/$id" $null).Code -eq 204) 'delete failed' } catch { $failed++ }
  }
  if ($null -ne $templateId) {
    try { Check 'delete template' ((Call 'Delete' "/api/anon/templates/$templateId" $null).Code -eq 204) 'delete failed' } catch { $failed++ }
  }
  if ($apiCreated) {
    try { Check 'delete API' ((Call 'Delete' "/api/apis/$slug" $null).Code -eq 204) 'delete failed' } catch { $failed++ }
  }
  if ($api2Created) {
    try { Check 'delete HysHys API' ((Call 'Delete' "/api/apis/$slug2" $null).Code -eq 204) 'delete failed' } catch { $failed++ }
  }
}

if ($failed -gt 0) { "$failed check(s) failed"; exit 1 }
'all checks passed'
