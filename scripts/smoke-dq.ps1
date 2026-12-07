# End-to-end check of the data quality check (not part of smoke.ps1): create an API with six optional fields, send
# 25 records with known problems (one per check, one tagged value, two missing required values, ten clean fillers),
# then assert exact counts from the run, the record lists, the suggested rules, a template and a saved result.
# Signs in as the admin with a web session (ADMIN_USER and ADMIN_PASSWORD from deploy\.env). Prints no passwords,
# tokens or record values. The saved result, the template and the API are deleted at the end, even after a failure.
$ErrorActionPreference = 'Stop'
$core = 'http://127.0.0.1:6100'
$agent = 'http://127.0.0.1:6101'
$envFile = Get-Content (Join-Path $PSScriptRoot '..\deploy\.env')
function EnvValue($name) { ($envFile | Where-Object { $_ -like "$name=*" } | Select-Object -First 1).Split('=', 2)[1] }
$slug = "dq-$(Get-Date -Format 'MMddHHmmss')"
$failed = 0
$headers = @{ 'X-Nordveil' = '1' }
$runIds = @()
$templateId = $null
$apiCreated = $false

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

function Counts($c) { "$($c.ok)/$($c.invalid)/$($c.missing)" }
function FieldCounts($c) { "$($c.ok)/$($c.invalid)/$($c.missing)/$($c.skipped)" }
# Names of the checks that failed, with their counts, sorted: "duplicate=2,minLength=1".
function ChecksOf($c) { (@($c.checks.PSObject.Properties | Sort-Object Name | ForEach-Object { "$($_.Name)=$($_.Value)" })) -join ',' }

try {
  # Sign in. -SessionVariable keeps the cookie; no Cookie header is built by hand.
  $login = '{"username":"' + (EnvValue 'ADMIN_USER') + '","password":"' + (EnvValue 'ADMIN_PASSWORD') + '"}'
  $r = Invoke-WebRequest -UseBasicParsing -Method Post -Uri "$core/api/auth/login" -Headers $headers -Body $login `
    -ContentType 'application/json' -SessionVariable session
  Check 'admin sign-in' ($r.StatusCode -eq 200) "status $($r.StatusCode)"

  # Every field is optional in the schema, so the agent accepts all records; the rules below make them required.
  $api = '{"slug":"' + $slug + '","name":"DQ smoke test","fields":[' +
    '{"name":"amount","type":"decimal","required":false,"reportable":false},' +
    '{"name":"order_id","type":"string","required":false,"reportable":false},' +
    '{"name":"channel","type":"string","required":false,"reportable":true},' +
    '{"name":"order_date","type":"datetime","required":false,"reportable":false},' +
    '{"name":"qty","type":"integer","required":false,"reportable":false},' +
    '{"name":"secret","type":"string","required":false,"reportable":false}]}'
  $made = Call 'Post' '/api/apis' $api
  $apiCreated = ($made.Code -eq 201)
  Check 'create API' $apiCreated "status $($made.Code)"

  $noRules = Call 'Post' '/api/dq/run' ('{"api":"' + $slug + '","rules":{"amount":{"required":true}}}')
  Check 'run on a draft API is 400' ($noRules.Code -eq 400) "status $($noRules.Code)"

  Check 'release API' ((Call 'Post' "/api/apis/$slug/release" '').Code -eq 200) 'release failed'
  $token = (Call 'Post' "/api/apis/$slug/tokens" '{"label":"smoke"}').Data.token
  $client = @{ Authorization = "Bearer $token" }
  Start-Sleep 7   # the agent reads releases every 5 s

  # The records, as (rule failures) -> record status. Rules: amount required, type, min 0, max 100000; order_id
  # required, unique, pattern ^ORD-[0-9]+$, 3 to 40 characters; channel web or store; order_date type, not in the
  # future, not before 2020. Every record also has a secret value in a field that is not reportable.
  #  R1  all fine (qty 3)                                      ok
  #  R2  amount -5                      min                    invalid
  #  R3  amount 200000                  max                    invalid
  #  R4  order_id "xx"                  minLength, pattern     invalid
  #  R5  order_id ORD- and 40 digits    maxLength              invalid
  #  R6, R7  the same order_id          duplicate (each)       invalid, invalid
  #  R8  channel "mail"                 allowed                invalid
  #  R9  order_date in the year 2200    future                 invalid
  #  R10 order_date in 2019             tooOld                 invalid
  #  R11 amount "abc"                   type (only)            invalid
  #  R12 order_date "not a date"        type                   invalid
  #  R13 amount is a tag                amount skipped         ok
  #  R14 no amount                      amount missing         missing
  #  R15 order_id is blanks             order_id missing       missing
  #  F1..F10 clean                                             ok
  $long = 'ORD-' + ('1' * 40)
  $records = @(
    '{"amount":10,"order_id":"ORD-1","channel":"web","order_date":"2024-01-01T00:00:00Z","qty":3}',
    '{"amount":-5,"order_id":"ORD-2","channel":"web"}',
    '{"amount":200000,"order_id":"ORD-3","channel":"web"}',
    '{"amount":1,"order_id":"xx","channel":"store"}',
    ('{"amount":1,"order_id":"' + $long + '","channel":"store"}'),
    '{"amount":1,"order_id":"ORD-6","channel":"web"}',
    '{"amount":1,"order_id":"ORD-6","channel":"store"}',
    '{"amount":1,"order_id":"ORD-8","channel":"mail"}',
    '{"amount":1,"order_id":"ORD-9","channel":"web","order_date":"2200-01-01T00:00:00Z"}',
    '{"amount":1,"order_id":"ORD-10","channel":"web","order_date":"2019-01-01T00:00:00Z"}',
    '{"amount":"abc","order_id":"ORD-11","channel":"store"}',
    '{"amount":1,"order_id":"ORD-12","channel":"store","order_date":"not a date"}',
    '{"amount":"<AMOUNT_1>","order_id":"ORD-13","channel":"store"}',
    '{"order_id":"ORD-14","channel":"web"}',
    '{"amount":1,"order_id":"   ","channel":"store"}'
  )
  foreach ($n in 1..10) {
    $channel = @('web', 'store')[$n % 2]
    $records += ('{"amount":2.5,"order_id":"ORD-10' + $n + '","channel":"' + $channel + '"}')
  }
  $batch = '[' + (($records | ForEach-Object { $_.TrimEnd('}') + ',"secret":"hidden-value"}' }) -join ',') + ']'
  $res = Invoke-WebRequest -UseBasicParsing -Method Post -Uri "$agent/v1/ingest/$slug" -Headers $client -Body $batch -ContentType 'application/json'
  Check 'ingest 25 records' ($res.StatusCode -eq 202) "status $($res.StatusCode)"
  # A run cuts its upper bound to the whole second and counts received_at < to.
  Start-Sleep 2

  $rules = '{"amount":{"required":true,"type":true,"min":0,"max":100000},' +
    '"order_id":{"required":true,"unique":true,"pattern":"^ORD-[0-9]+$","minLength":3,"maxLength":40},' +
    '"channel":{"allowed":["web","store"]},' +
    '"order_date":{"type":true,"notFuture":true,"notBefore":"2020-01-01T00:00:00Z"}}'
  $def = '{"api":"' + $slug + '","rules":' + $rules + ',"range":null,"bucket":"auto","tz":"Europe/Helsinki"}'

  # Bad definitions are 400, an unknown API is 404.
  $bads = @{
    'unknown field'      = '{"api":"' + $slug + '","rules":{"nope":{"required":true}}}'
    'no rules'           = '{"api":"' + $slug + '","rules":{}}'
    'empty rule'         = '{"api":"' + $slug + '","rules":{"amount":{"required":false}}}'
    'min on a string'    = '{"api":"' + $slug + '","rules":{"order_id":{"min":1}}}'
    'pattern on a number' = '{"api":"' + $slug + '","rules":{"amount":{"pattern":"a"}}}'
    'bad pattern'        = '{"api":"' + $slug + '","rules":{"order_id":{"pattern":"("}}}'
    'min above max'      = '{"api":"' + $slug + '","rules":{"amount":{"min":2,"max":1}}}'
    'notFuture on string' = '{"api":"' + $slug + '","rules":{"order_id":{"notFuture":true}}}'
    'unique on decimal'  = '{"api":"' + $slug + '","rules":{"amount":{"unique":true}}}'
  }
  foreach ($k in $bads.Keys) {
    Check "validation: $k is 400" ((Call 'Post' '/api/dq/run' $bads[$k]).Code -eq 400) 'not 400'
  }
  Check 'validation: unknown API is 404' ((Call 'Post' '/api/dq/run' '{"api":"no-such-api","rules":{"a":{"required":true}}}').Code -eq 404) 'not 404'
  $anon = try { (Invoke-WebRequest -UseBasicParsing -Method Post -Uri "$core/api/dq/run" -Headers $headers -Body $def -ContentType 'application/json').StatusCode } catch { [int]$_.Exception.Response.StatusCode }
  Check 'run without a session is 401' ($anon -eq 401) "status $anon"

  $expectedTotal = 25
  $run = Call 'Post' '/api/dq/run' $def
  Check 'run: status 200' ($run.Code -eq 200) "status $($run.Code)"
  if ($run.Code -eq 200) {
    $d = $run.Data
    $f = @{}
    foreach ($x in $d.fields) { $f[$x.name] = $x }
    Check "run: total is $expectedTotal" ($d.total -eq $expectedTotal) "total $($d.total)"
    Check 'run: record statuses ok/invalid/missing are 12/11/2' ((Counts $d.records) -eq '12/11/2') (Counts $d.records)
    Check 'run: amount ok/invalid/missing/skipped are 20/3/1/1, checks max=1,min=1,type=1' `
      ((FieldCounts $f['amount']) -eq '20/3/1/1' -and (ChecksOf $f['amount']) -eq 'max=1,min=1,type=1') "$(FieldCounts $f['amount']) $(ChecksOf $f['amount'])"
    Check 'run: order_id 20/4/1/0, checks duplicate=2,maxLength=1,minLength=1,pattern=1' `
      ((FieldCounts $f['order_id']) -eq '20/4/1/0' -and (ChecksOf $f['order_id']) -eq 'duplicate=2,maxLength=1,minLength=1,pattern=1') "$(FieldCounts $f['order_id']) $(ChecksOf $f['order_id'])"
    Check 'run: channel 24/1/0/0, checks allowed=1' ((FieldCounts $f['channel']) -eq '24/1/0/0' -and (ChecksOf $f['channel']) -eq 'allowed=1') "$(FieldCounts $f['channel']) $(ChecksOf $f['channel'])"
    Check 'run: order_date 22/3/0/0, checks future=1,tooOld=1,type=1' `
      ((FieldCounts $f['order_date']) -eq '22/3/0/0' -and (ChecksOf $f['order_date']) -eq 'future=1,tooOld=1,type=1') "$(FieldCounts $f['order_date']) $(ChecksOf $f['order_date'])"
    $seriesTotal = 0
    $seriesInvalid = 0
    foreach ($b in $d.series) { $seriesTotal += $b.total; $seriesInvalid += $b.records.invalid }
    Check 'run: series totals add up to the total' ($seriesTotal -eq $d.total -and $seriesInvalid -eq $d.records.invalid) "series $seriesTotal, invalid $seriesInvalid"
    Check 'run: the range is resolved to a to time' ($null -ne $d.definition.range.to) 'no to'

    $defJson = $d.definition | ConvertTo-Json -Depth 8 -Compress
    $listing = Call 'Post' '/api/dq/records' ('{"definition":' + $defJson + ',"status":"invalid","limit":100,"offset":0}')
    Check 'records: 11 invalid records' ($listing.Code -eq 200 -and $listing.Data.total -eq 11 -and @($listing.Data.records).Count -eq 11) "status $($listing.Code)"
    $r2 = @($listing.Data.records | Where-Object { $_.data.amount -eq -5 })
    Check 'records: the record with amount -5 fails min only, with its data' `
      ($r2.Count -eq 1 -and $r2[0].status -eq 'invalid' -and $r2[0].fields.amount.status -eq 'invalid' -and (@($r2[0].fields.amount.checks) -join ',') -eq 'min' -and $r2[0].fields.order_id.status -eq 'ok') 'record not found or wrong'
    $dups = @($listing.Data.records | Where-Object { @($_.fields.order_id.checks) -contains 'duplicate' })
    Check 'records: two records are duplicates' ($dups.Count -eq 2) "found $($dups.Count)"
    $r4 = @($listing.Data.records | Where-Object { $_.data.order_id -eq 'xx' })
    Check 'records: order_id xx fails minLength and pattern' ($r4.Count -eq 1 -and (@($r4[0].fields.order_id.checks) -join ',') -eq 'minLength,pattern') 'wrong checks'

    $byField = Call 'Post' '/api/dq/records' ('{"definition":' + $defJson + ',"status":"invalid","field":"amount","limit":100,"offset":0}')
    Check 'records: 3 records with an invalid amount' ($byField.Code -eq 200 -and $byField.Data.total -eq 3) "status $($byField.Code)"
    $missing = Call 'Post' '/api/dq/records' ('{"definition":' + $defJson + ',"status":"missing","limit":100,"offset":0}')
    Check 'records: 2 records with a missing value' ($missing.Code -eq 200 -and $missing.Data.total -eq 2) "status $($missing.Code)"
    $page = Call 'Post' '/api/dq/records' ('{"definition":' + $defJson + ',"status":"ok","limit":5,"offset":10}')
    Check 'records: ok list has 12, a page of 5 from offset 10 holds 2' ($page.Code -eq 200 -and $page.Data.total -eq 12 -and @($page.Data.records).Count -eq 2) "status $($page.Code)"
    $skipped = Call 'Post' '/api/dq/records' ('{"definition":' + $defJson + ',"status":"ok","field":"amount","limit":100,"offset":0}')
    Check 'records: 20 records with an ok amount' ($skipped.Code -eq 200 -and $skipped.Data.total -eq 20) "status $($skipped.Code)"
    Check 'records: a bad status is 400' ((Call 'Post' '/api/dq/records' ('{"definition":' + $defJson + ',"status":"failed"}')).Code -eq 400) 'not 400'

    $save = Call 'Post' '/api/dq/runs' ('{"name":"smoke result","definition":' + $defJson + '}')
    Check 'save results: 201' ($save.Code -eq 201) "status $($save.Code)"
    if ($save.Code -eq 201) {
      $runIds += $save.Data.id
      $listed = @((Call 'Get' '/api/dq/runs' $null).Data.results | Where-Object { $_.id -eq $save.Data.id })
      Check 'save results: listed with the same counts' ($listed.Count -eq 1 -and $listed[0].total -eq $expectedTotal -and (Counts $listed[0].records) -eq '12/11/2') "listed $($listed.Count)"
      $one = Call 'Get' "/api/dq/runs/$($save.Data.id)" $null
      Check 'save results: opens with a series and the checks' ($one.Code -eq 200 -and @($one.Data.result.series).Count -ge 1 -and $one.Data.result.fields[0].name -eq 'amount') "status $($one.Code)"
    }
    $relative = Call 'Post' '/api/dq/runs' ('{"name":"relative","definition":' + $def + '}')
    Check 'save results: a definition without an absolute range is 400' ($relative.Code -eq 400) "status $($relative.Code)"
  }

  # Suggestions: for every declared field. amount has a negative value, so no min; secret is not reportable, so no
  # allowed list and none of its values in the answer.
  $sug = Call 'Post' '/api/dq/suggest' ('{"api":"' + $slug + '"}')
  Check 'suggest: status 200' ($sug.Code -eq 200) "status $($sug.Code)"
  if ($sug.Code -eq 200) {
    $rs = $sug.Data.rules
    $text = $sug.Data | ConvertTo-Json -Depth 8 -Compress
    Check 'suggest: amount has type only (a negative value is stored)' ($rs.amount.type -eq $true -and $null -eq $rs.amount.min -and $null -eq $rs.amount.required) 'wrong rule'
    Check 'suggest: qty has type and min 0' ($rs.qty.type -eq $true -and $rs.qty.min -eq 0) 'wrong rule'
    Check 'suggest: order_date has type and notFuture' ($rs.order_date.type -eq $true -and $rs.order_date.notFuture -eq $true) 'wrong rule'
    Check 'suggest: channel allowed is mail, store, web (sorted)' ((@($rs.channel.allowed) -join ',') -eq 'mail,store,web') "allowed $(@($rs.channel.allowed) -join ',')"
    Check 'suggest: secret has no allowed list and its value is not in the answer' ($null -eq $rs.secret.allowed -and $text -notlike '*hidden-value*') 'value leaked'
    Check 'suggest: order_id is not unique (not required in the schema)' ($null -eq $rs.order_id.unique) 'unique'
    Check 'suggest: unknown API is 404' ((Call 'Post' '/api/dq/suggest' '{"api":"no-such-api"}').Code -eq 404) 'not 404'
    # What is suggested is a valid definition.
    $again = Call 'Post' '/api/dq/run' ('{"api":"' + $slug + '","rules":' + ($rs | ConvertTo-Json -Depth 8 -Compress) + ',"range":null}')
    Check 'suggest: the suggested rules run' ($again.Code -eq 200 -and $again.Data.total -eq $expectedTotal) "status $($again.Code)"
  }

  # A template: create, run by id with the same API as the override, delete.
  $tpl = Call 'Post' '/api/dq/templates' ('{"name":"smoke template","definition":' + $def + '}')
  Check 'template: create 201' ($tpl.Code -eq 201) "status $($tpl.Code)"
  if ($tpl.Code -eq 201) {
    $templateId = $tpl.Data.id
    $byTemplate = Call 'Post' '/api/dq/run' ('{"templateId":' + $templateId + ',"api":"' + $slug + '"}')
    Check 'template: run by id gives the same total and statuses' `
      ($byTemplate.Code -eq 200 -and $byTemplate.Data.total -eq $expectedTotal -and (Counts $byTemplate.Data.records) -eq '12/11/2') "status $($byTemplate.Code)"
    Check 'template: it is listed' (@((Call 'Get' '/api/dq/templates' $null).Data.templates | Where-Object { $_.id -eq $templateId }).Count -eq 1) 'not listed'
    $upd = Call 'Put' "/api/dq/templates/$templateId" ('{"name":"smoke template 2","definition":' + $def + '}')
    Check 'template: update 200' ($upd.Code -eq 200 -and $upd.Data.name -eq 'smoke template 2') "status $($upd.Code)"
  }
  Check 'template: unknown id is 404' ((Call 'Post' '/api/dq/run' '{"templateId":999999999}').Code -eq 404) 'not 404'
} catch {
  "FAIL  unexpected error: $($_.Exception.Message)"
  $failed++
} finally {
  # Clean up, also after a failed step. Each delete is tried on its own.
  foreach ($id in $runIds) {
    try { Check 'delete saved result' ((Call 'Delete' "/api/dq/runs/$id" $null).Code -eq 204) 'delete failed' } catch { $failed++ }
  }
  if ($null -ne $templateId) {
    try { Check 'delete template' ((Call 'Delete' "/api/dq/templates/$templateId" $null).Code -eq 204) 'delete failed' } catch { $failed++ }
  }
  if ($apiCreated) {
    try { Check 'delete API' ((Call 'Delete' "/api/apis/$slug" $null).Code -eq 204) 'delete failed' } catch { $failed++ }
  }
}

if ($failed -gt 0) { "$failed check(s) failed"; exit 1 }
'all checks passed'
