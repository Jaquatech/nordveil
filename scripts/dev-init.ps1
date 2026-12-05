# Creates deploy\.env with random local passwords. Does nothing if the file exists. Never commit it.
$ErrorActionPreference = 'Stop'
$file = Join-Path $PSScriptRoot '..\deploy\.env'
if (Test-Path $file) { 'deploy\.env exists, left unchanged'; return }
function Secret {
  $bytes = New-Object byte[] 24
  [Security.Cryptography.RandomNumberGenerator]::Create().GetBytes($bytes)
  -join ($bytes | ForEach-Object { $_.ToString('x2') })
}
$lines = 'POSTGRES_PASSWORD', 'CLICKHOUSE_PASSWORD', 'ADMIN_TOKEN', 'INTERNAL_TOKEN' | ForEach-Object { "$_=$(Secret)" }
[IO.File]::WriteAllLines($file, [string[]]$lines)
'created deploy\.env'
