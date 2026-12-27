# Backup do schema public do Supabase com pg_dump (formato custom), rodando no Docker.
# Uso: .\scripts\backup-db.ps1 [-OutDir C:\caminho]
# Restaurar: pg_restore --no-owner --no-privileges -d <URL_DESTINO> <arquivo.dump>
#   (antes, no destino: CREATE SCHEMA extensions; CREATE EXTENSION vector SCHEMA extensions;
#    ALTER DATABASE <banco> SET search_path = public, extensions; sem isso canonical_products não volta. Erros de
#    role "authenticated" e schema "auth" nas políticas RLS são esperados fora do Supabase)
param(
    [string]$OutDir = (Join-Path $HOME 'Backups\pechincha')
)
$ErrorActionPreference = 'Stop'

$envFile = Join-Path $PSScriptRoot '..\backend\.env'
$line = Get-Content $envFile | Where-Object { $_ -match '^DATABASE_URL=' } | Select-Object -First 1
if (-not $line) { throw "DATABASE_URL não encontrado em $envFile" }
$env:PGURL = ($line -replace '^DATABASE_URL=', '').Trim().Trim('"')

New-Item -ItemType Directory -Force -Path $OutDir | Out-Null
$name = "pechincha-$(Get-Date -Format 'yyyyMMdd-HHmmss').dump"

# A URL vai por variável de ambiente (-e PGURL) para não aparecer na linha de comando.
docker run --rm -e PGURL -v "${OutDir}:/out" postgres:17-alpine `
    sh -c "pg_dump `"`$PGURL`" --schema=public --format=custom --no-owner --no-privileges --file=/out/$name"
$code = $LASTEXITCODE
Remove-Item Env:PGURL

$file = Join-Path $OutDir $name
if ($code -ne 0) {
    if (Test-Path $file) { Remove-Item $file }
    throw "pg_dump falhou (exit $code)"
}
"Backup salvo: $file ($([math]::Round((Get-Item $file).Length / 1KB)) KB)"
