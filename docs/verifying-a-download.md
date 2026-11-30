# Verifying a download

Three independent checks exist, and none of them costs anything.

| Check | What it proves | Needs |
|---|---|---|
| SHA-256 against `installer-checksums.txt` | The bytes are the ones the release lists | Nothing |
| Authenticode signature | Who published the file and that it was not changed after signing | A signed release |
| Build provenance attestation | The file was produced by this repository's workflow, from a specific commit | [GitHub CLI](https://cli.github.com/) |

## One command

```powershell
# From the folder that holds the downloaded installer
.\scripts\verify-download.ps1 .\handdrop-setup_0.1.2.1_windows_amd64.exe
```

The script prints the SHA-256, compares it with a `checksums.txt` or
`installer-checksums.txt` beside the file when one is there, reports the
Authenticode status, and runs `gh attestation verify` when the GitHub CLI is
installed. It exits non-zero only for a hash mismatch or an invalid signature;
an unsigned build is reported as `NotSigned`, not as a failure.

## By hand

```powershell
Get-FileHash .\handdrop-setup_0.1.2.1_windows_amd64.exe -Algorithm SHA256
Get-AuthenticodeSignature .\handdrop-setup_0.1.2.1_windows_amd64.exe | Format-List Status, SignerCertificate
gh attestation verify .\handdrop-setup_0.1.2.1_windows_amd64.exe --repo PedroNascimento09/HandDrop
```

`Status` is `Valid` for a signed file with a trusted chain, `NotSigned` for an
unsigned build, and `HashMismatch` or `NotTrusted` when something is wrong.
Current releases are unsigned until the free SignPath Foundation certificate is
approved ([code-signing.md](code-signing.md)); the hash and the attestation
still cover them.

## Why Windows still shows a warning

SmartScreen keeps reputation per publisher certificate and per file hash. An
unsigned build starts from zero on every new version, so Windows shows
"Windows protected your PC" even when the file is exactly the one published
here. That warning is about reputation, not about the checks above: if the hash
and the attestation match, the bytes are the ones this project built.

The proof is in the attestation, not in the prompt:

```text
gh attestation verify ... --repo PedroNascimento09/HandDrop
```

It fails if the file was rebuilt, modified, or uploaded by anything other than
this repository's workflow.
