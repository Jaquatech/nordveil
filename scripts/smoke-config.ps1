# End-to-end check of configuration export and import. Makes a temporary API, report and dashboard, exports,
# deletes them, imports them back and removes them again.
$ErrorActionPreference = 'Stop'
$root = Split-Path $PSScriptRoot -Parent
$envFile = Get-Content (Join-Path $root 'deploy\.env')
$token = (($envFile | Where-Object { $_ -match '^ADMIN_TOKEN=' }) -replace '^ADMIN_TOKEN=', '').Trim()
$base = 'http://localhost:6100'
$headers = @{ Authorization = "Bearer $token"; 'X-Nordveil' = '1' }
function Call($method, $path, $body) {
  $a = @{ Method = $method; Uri = "$base$path"; Headers = $headers }
  if ($body) { $a.Body = ($body | ConvertTo-Json -Depth 20 -Compress); $a.ContentType = 'application/json' }
  Invoke-RestMethod @a
}
function Assert($ok, $what) { if (-not $ok) { throw "FAILED: $what" }; "ok: $what" }
$slug = 'smoke-config'
$name = 'Smoke config'
function Cleanup {
  foreach ($d in @((Call GET '/api/dashboards').dashboards | Where-Object { $_.name -eq $name })) { Call DELETE "/api/dashboards/$($d.id)" | Out-Null }
  if (@((Call GET '/api/apis').apis | Where-Object { $_.slug -eq $slug }).Count) { Call DELETE "/api/apis/$slug" | Out-Null }
}
Cleanup
try {
  Call POST '/api/apis' @{ slug = $slug; name = $name; fields = @(@{ name = 'amount'; type = 'number'; required = $true; reportable = $true }) } | Out-Null
  Call POST "/api/apis/$slug/release" | Out-Null
  $report = Call POST '/api/reports' @{ name = $name; definition = @{ api = $slug; tz = 'UTC'; measure = @{ op = 'count' }; chart = 'bar' } }
  Call POST '/api/dashboards' @{ name = $name; definition = @{ refreshSeconds = 0; tiles = @(@{ reportId = $report.id; width = 'half' }) } } | Out-Null
  $pack = Call GET '/api/config/export'
  Assert ((($pack | ConvertTo-Json -Depth 20) -notmatch 'token|password')) 'export has no tokens or passwords'
  $same = Call POST '/api/config/import' @{ apply = $false; package = $pack }
  Assert (@($same.items | Where-Object { $_.action -eq 'add' }).Count -eq 0) 'nothing to add to the same environment'
  Cleanup
  $preview = Call POST '/api/config/import' @{ apply = $false; package = $pack }
  Assert (@($preview.items | Where-Object { $_.action -eq 'add' }).Count -ge 3) 'preview adds the deleted items'
  Assert (@((Call GET '/api/apis').apis | Where-Object { $_.slug -eq $slug }).Count -eq 0) 'preview changes nothing'
  Call POST '/api/config/import' @{ apply = $true; package = $pack } | Out-Null
  $newReport = (Call GET '/api/reports').reports | Where-Object { $_.name -eq $name }
  $dash = (Call GET '/api/dashboards').dashboards | Where-Object { $_.name -eq $name }
  Assert ($newReport -and $dash.definition.tiles[0].reportId -eq $newReport.id) 'dashboard tile points to the imported report'
  Assert (@((Call GET "/api/apis/$slug/tokens").tokens).Count -eq 0) 'imported API has no tokens'
} finally { Cleanup }
'config smoke passed'
