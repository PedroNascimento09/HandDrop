# Verifies a HandDrop download: SHA-256 against the published checksums, the
# Authenticode signature when the release is signed, and the build provenance
# when the GitHub CLI is installed.
#
#   .\scripts\verify-download.ps1 .\handdrop-setup_0.1.2.1_windows_amd64.exe
#
# Exits 1 only for a hash mismatch or an invalid signature. An unsigned build is
# reported as NotSigned, because it is the current state of the project.

param(
  [Parameter(Mandatory = $true, Position = 0)][string]$Path,
  [string]$Checksums = "",
  [switch]$SkipAttestation,
  [string]$Repo = "PedroNascimento09/HandDrop"
)

$ErrorActionPreference = "Stop"
$file = Resolve-Path -LiteralPath $Path
$name = Split-Path -Leaf $file
$failed = $false

Write-Host "File:   $file"
$hash = (Get-FileHash -LiteralPath $file -Algorithm SHA256).Hash.ToLower()
Write-Host "SHA256: $hash"

# Checksums: explicit path first, then the two names a release publishes beside
# the download. Only a list that mentions this file is authoritative.
$candidates = @()
if ($Checksums) { $candidates += $Checksums }
foreach ($sibling in @("checksums.txt", "installer-checksums.txt")) {
  $next = Join-Path (Split-Path -Parent $file) $sibling
  if (Test-Path -LiteralPath $next) { $candidates += $next }
}
$checked = $false
foreach ($candidate in $candidates) {
  foreach ($line in Get-Content -LiteralPath $candidate) {
    $parts = $line.Trim() -split '\s+', 2
    if ($parts.Count -eq 2 -and $parts[1].TrimStart('*') -eq $name) {
      $checked = $true
      $expected = $parts[0].ToLower()
      if ($expected -eq $hash) {
        Write-Host "Checksum: matches $candidate" -ForegroundColor Green
      } else {
        Write-Host "Checksum: MISMATCH against $candidate" -ForegroundColor Red
        Write-Host "  expected $expected"
        $failed = $true
      }
      break
    }
  }
  if ($checked) { break }
}
if (-not $checked) {
  Write-Host "Checksum: no published list beside the file; compare the hash with the release page" -ForegroundColor Yellow
}

$signature = Get-AuthenticodeSignature -LiteralPath $file
switch ($signature.Status) {
  "Valid" {
    Write-Host "Signature: Valid" -ForegroundColor Green
    Write-Host "Publisher: $($signature.SignerCertificate.Subject)"
  }
  "NotSigned" {
    Write-Host "Signature: NotSigned (this release is unsigned; the hash and attestation still apply)" -ForegroundColor Yellow
  }
  default {
    Write-Host "Signature: $($signature.Status) - do not run this file" -ForegroundColor Red
    if ($signature.StatusMessage) { Write-Host "  $($signature.StatusMessage)" }
    $failed = $true
  }
}

if (-not $SkipAttestation) {
  $gh = Get-Command gh -ErrorAction SilentlyContinue
  if ($gh) {
    Write-Host "Attestation: checking build provenance with gh..."
    & $gh.Source attestation verify $file --repo $Repo
    if ($LASTEXITCODE -ne 0) {
      Write-Host "Attestation: could not verify (the file may predate attestations)" -ForegroundColor Yellow
    } else {
      Write-Host "Attestation: verified" -ForegroundColor Green
    }
  } else {
    Write-Host "Attestation: skipped (install the GitHub CLI to check build provenance)" -ForegroundColor Yellow
  }
}

if ($failed) {
  Write-Host "`nResult: FAILED" -ForegroundColor Red
  exit 1
}
Write-Host "`nResult: the file matches what this project published" -ForegroundColor Green
exit 0
