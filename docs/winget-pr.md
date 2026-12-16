# Winget: update PR #491946 from 0.1.0 to 0.1.5

PR #491946 (`New package: HandDrop.HandDrop version 0.1.0`) passed validation on
29 Nov 2026 (`Azure-Pipeline-Passed`, `Validation-Completed`) and waits only for
a moderator. The queue for new packages is FIFO and slow (2-3 weeks is normal).
Do not open a second PR; there is a limit on concurrent PRs.

## Steps

1. On the PR branch, replace the `0.1.0/` folder with the `0.1.5/` folder from
   `packaging/winget/manifests/h/HandDrop/HandDrop/0.1.5/` in HandDrop.
   A winget PR must contain exactly one version folder.
2. The 0.1.5 manifests use `ManifestVersion: 1.10.0`, `InstallerLocale`,
   `UpgradeBehavior`, `ElevationRequirement: none` and Inno silent switches.
   `scripts/update-packaging.sh` renders them, so regenerate instead of
   hand-editing: `scripts/update-packaging.sh 0.1.5 dist/checksums.txt`
3. Validate locally (Windows):
   ```powershell
   winget validate --manifest packaging\winget\manifests\h\HandDrop\HandDrop\0.1.5
   winget install --manifest packaging\winget\manifests\h\HandDrop\HandDrop\0.1.5
   ```
4. Push to the PR branch. The bot re-runs validation. If it stalls, a moderator
   can comment `@wingetbot run`.
5. Comment once on the PR with a short summary. Do not bump daily.

## Why it was slow

- New packages go to the slow queue; updates of existing packages go faster.
- The installer is unsigned, so SmartScreen flagged the URL
  (`URL-Validation-Error`) on 28 Nov. It cleared after the hash fixes.
- Signing the installer (see `docs/code-signing.md`) removes that flag for
  future versions.
