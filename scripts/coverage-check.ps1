# Enforces a minimum total coverage threshold (default 70%).
param(
    [double]$Threshold = 70.0,
    [string]$Profile   = "coverage.out"
)

$ErrorActionPreference = "Stop"

if (-not (Test-Path $Profile)) {
    Write-Error "coverage profile '$Profile' not found. Run: go test -coverprofile=$Profile ..."
}

$line = (& go tool cover -func=$Profile) | Select-String "^total:"
if (-not $line) { Write-Error "could not parse coverage total" }

$pct = [double]([regex]::Match($line.ToString(), '([\d\.]+)%').Groups[1].Value)
Write-Host ("Coverage: {0:N1}%  (threshold {1:N1}%)" -f $pct, $Threshold)

if ($pct -lt $Threshold) {
    Write-Error ("coverage {0:N1}% is below threshold {1:N1}%" -f $pct, $Threshold)
    exit 1
}
Write-Host "PASS: coverage gate satisfied."
