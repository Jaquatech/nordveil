# Creates deploy\.env with random local settings. If the file exists, adds only the keys it lacks and leaves
# existing lines unchanged. Prints key names, never values. Never commit deploy\.env.
$ErrorActionPreference = 'Stop'
$file = Join-Path $PSScriptRoot '..\deploy\.env'
$exists = Test-Path $file
function Secret {
  $bytes = New-Object byte[] 24
  [Security.Cryptography.RandomNumberGenerator]::Create().GetBytes($bytes)
  -join ($bytes | ForEach-Object { $_.ToString('x2') })
}
$keys = 'POSTGRES_PASSWORD', 'CLICKHOUSE_PASSWORD', 'ADMIN_TOKEN', 'INTERNAL_TOKEN', 'ADMIN_USER', 'ADMIN_PASSWORD'
$present = @()
if ($exists) {
  $present = @(Get-Content $file | ForEach-Object { ($_ -split '=', 2)[0].Trim() })
}
$lines = @()
$added = @()
foreach ($key in $keys) {
  if ($present -contains $key) { continue }
  $value = if ($key -eq 'ADMIN_USER') { 'admin' } else { Secret }
  $lines += "$key=$value"
  $added += $key
}
if ($added.Count -eq 0) { 'deploy\.env has all keys, left unchanged'; return }
$utf8 = New-Object Text.UTF8Encoding $false
if ($exists) {
  $text = [IO.File]::ReadAllText($file)
  $prefix = if ($text.Length -gt 0 -and -not $text.EndsWith("`n")) { "`r`n" } else { '' }
  [IO.File]::AppendAllText($file, $prefix + (($lines -join "`r`n") + "`r`n"), $utf8)
  'added to deploy\.env: ' + ($added -join ', ')
} else {
  [IO.File]::WriteAllText($file, (($lines -join "`r`n") + "`r`n"), $utf8)
  'created deploy\.env with: ' + ($added -join ', ')
}
