# Code signing without spending money

HandDrop can be Authenticode-signed for free. The certificate is issued and kept
by **SignPath Foundation**, a non-profit that signs open-source projects through
SignPath.io, and the signing runs from this repository's GitHub Actions.

Nothing here has been submitted: the application needs the owner's identity,
account and approval. Until it is approved, releases stay unsigned and say so.

## What it costs and what it changes

- **Cost:** nothing. SignPath provides the OV-level certificate and the HSM that
  holds its private key.
- **Publisher name:** the signature names *SignPath Foundation*, because they
  are the certificate holder and they vouch that the binary came from this
  repository. It does not say "Pedro Nascimento".
- **SmartScreen:** a signature shows a verified publisher, but Windows still
  builds reputation per publisher and per file hash. Microsoft's own guidance
  says a newly signed binary can warn until it accumulates downloads. Signature
  removes "unknown publisher"; it does not guarantee a warning-free first run.
- **What stays free:** checksums, SBOM, build-provenance attestations and the
  verification script in this repository work with or without a certificate.

## Eligibility, checked against this project

SignPath Foundation's conditions:

| Condition | HandDrop |
|---|---|
| OSI-approved licence, no commercial dual licensing | MIT, `LICENSE`. |
| No proprietary components | Go standard library plus three open-source modules. |
| Actively maintained | Regular releases, each with a changelog and checksums. |
| Already released in the form to sign | Windows installers and portable builds on GitHub Releases. |
| Functionality described on the download page | `README.md` and each release's notes. |
| No malware or unwanted programs | A local file server; no telemetry, no network egress. |
| Privacy respected | Nothing leaves the LAN; there is no account and no analytics. |

## Owner steps

These need a human; an agent cannot create the account or accept the terms.

1. Apply at <https://signpath.org/apply.html> with the repository URL
   `https://github.com/PedroNascimento09/HandDrop` and the MIT licence.
2. When approved, create the project in SignPath.io with the slug `handdrop`
   and a **release-signing** policy that requires:
   - the artifact to come from a GitHub-hosted runner in this repository;
   - the build to be the one submitted, not a re-upload.
3. Copy the organization ID and create an API token, then add them to the
   repository:
   - secret `SIGNPATH_API_TOKEN`
   - variable `SIGNPATH_ORGANIZATION_ID`
4. The signing job is already in `.github/workflows/release.yml` (job
   `signpath`, guarded by the variable so a release still succeeds before
   approval). Keep the workflow and the sample below in sync.

```yaml
  signpath:
    name: signpath (free OSS signing)
    runs-on: windows-latest
    needs: [release, installer]
    # Stays skipped until the SignPath organization exists.
    if: vars.SIGNPATH_ORGANIZATION_ID != ''
    permissions:
      contents: write
      id-token: write
    steps:
      - uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1

      - name: Download the Windows assets
        shell: bash
        env:
          GH_TOKEN: ${{ secrets.GITHUB_TOKEN }}
        run: |
          set -euo pipefail
          mkdir -p unsigned
          gh release download "$GITHUB_REF_NAME" \
            --pattern "handdrop-setup_*.exe" \
            --pattern "handdrop-tray_windows_*.exe" \
            --dir unsigned

      - name: Upload the unsigned artifact
        id: upload-unsigned
        uses: actions/upload-artifact@v4
        with:
          name: handdrop-windows-unsigned
          path: unsigned/*.exe

      - name: Submit the signing request
        uses: signpath/github-action-submit-signing-request@v1
        with:
          api-token: ${{ secrets.SIGNPATH_API_TOKEN }}
          organization-id: ${{ vars.SIGNPATH_ORGANIZATION_ID }}
          project-slug: handdrop
          signing-policy-slug: release-signing
          github-artifact-id: ${{ steps.upload-unsigned.outputs.artifact-id }}
          wait-for-completion: true
          output-artifact-directory: signed

      - name: Replace the release assets and their checksums
        shell: bash
        env:
          GH_TOKEN: ${{ secrets.GITHUB_TOKEN }}
        run: |
          set -euo pipefail
          gh release upload "$GITHUB_REF_NAME" signed/*.exe --clobber
          ( cd signed && sha256sum *.exe > installer-checksums.txt )
          gh release upload "$GITHUB_REF_NAME" signed/installer-checksums.txt --clobber
```

The exact input names come from the policy page SignPath shows after approval;
copy them from there rather than guessing. The order matters: the signed bytes
are uploaded **before** the checksums are regenerated, otherwise the published
hash describes the unsigned file and every verification fails.

## After approval

- Set `REQUIRE_SIGNATURE=1` in the release job only if every release must be
  signed; otherwise a failed SignPath run leaves an unsigned release instead of
  no release.
- Regenerate the checksums after signing. A checksum published for the unsigned
  file will not match the signed one.
- Keep `docs/verifying-a-download.md` accurate: it is what a cautious user
  reads before running the installer.
