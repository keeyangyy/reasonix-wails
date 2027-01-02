# Releasing Reasonix Wails

This project ships one user-facing release line: Windows x64 desktop,
distributed from `keeyangyy/reasonix-wails`. There is no npm package, no
Homebrew tap, no CLI multi-platform matrix and no R2/CDN mirror.

## 1. Owner

| Role | Person | Responsibility |
| --- | --- | --- |
| Release owner | @keeyangyy | Decides the version, writes the notes, dispatches the release, verifies, recovers. |

## 2. Preconditions

| ID | Check | Command |
| --- | --- | --- |
| P1 | All code PRs are merged and the target commit is the fetched `origin/main` head. | `git fetch origin main && git rev-parse origin/main` |
| P2 | The full CI on that commit is green; a flaky job is rerun, not ignored. | `gh run list --branch main --commit <sha> --json name,conclusion` |
| P3 | The release commit changes only `CHANGELOG.md` and `release-notes/releases.json`. | `git diff --name-only <prev> <sha>` |
| P4 | The version has three numeric segments (`X.Y.Z`, optional `-beta.N`). | — |
| P5 | `MINISIGN_PRIVATE_KEY` and `MINISIGN_PASSWORD` secrets exist and `wails-latest` points at this line. | `gh secret list`, `gh release view wails-latest` |

## 3. Steps

1. From `main`, open `release/vX.Y.Z`; edit only `CHANGELOG.md` and
   `release-notes/releases.json`; open a PR (it runs the docs lane) and merge
   after `gate` is green.
2. After merge, the main push runs the full CI; wait until P2 holds on that
   commit. That commit is the tag target.
3. Actions → **Release (manual)**; enter `X.Y.Z` (no leading `v`) and the
   release notes. The workflow runs the memory job, verifies the commit is
   documentation-only and waits for that commit's CI; on green it creates the
   annotated tag `vX.Y.Z`, creates a **draft** GitHub Release, and dispatches
   **Build release Windows**.
4. **Build release Windows** builds the desktop app, installer and CLI, signs
   the updater and manifest with Minisign, uploads assets, writes `latest.json`
   and refreshes the `wails-latest` anchor catalog, then publishes the release
   only once all assets are present.
5. Pushing a tag directly (`git push origin vX.Y.Z`) also triggers
   `build-release-windows.yml` but skips the "CI must be green first" gate.
   Do not use it except deliberately republishing an existing tag.

## 4. Verification

| ID | Expected | Command |
| --- | --- | --- |
| V1 | The tag points at the target commit and the Release is not draft. | `gh release view <tag> -R keeyangyy/reasonix-wails --json isDraft,targetCommitish,name` |
| V2 | Assets are complete: `Reasonix-windows-amd64-portable.exe`, its `.minisig`, `Reasonix-windows-amd64-installer.exe`, `reasonix-cli-windows-amd64.exe`, `latest.json`. | `gh release view <tag> -R keeyangyy/reasonix-wails --json assets --jq '.assets[].name'` |
| V3 | `wails-latest` has updated `latest.json` / `versions.json` with the new version. | `gh release download wails-latest -p latest.json -O -` |
| V4 | The remote body matches the local notes. | `gh release view <tag> --json body` |

A successful asset download alone does not prove the in-app update is published.

## 5. Recovery

| Symptom | Cause | Action |
| --- | --- | --- |
| Build failed after a draft was created. | Workflow or runner fault. | Re-dispatch `build-release-windows.yml` with the tag; a draft may be rebuilt/replaced. |
| The version Release is already public. | It was built and published. | Do not replace assets or move the tag; release the next patch version. |
| The version Release is public but `wails-latest` was not updated. | Anchor step failed after publication. | Dispatch `build-release-windows.yml` with `tag` and `anchor_only=true`; it reuses the published `latest.json` and updates only the mutable anchor/catalog. |
| The tag points at the wrong commit. | Tagging error. | Before publication: delete and recreate the tag; after publication: never move it, release the next patch. |
| A release exists without all assets or before completion. | Partial publish. | Do not treat it as released; finish the build or compute the draft path per workflow. |

## 6. Release note format

Notes are required. Skeleton:

```text
<1~3 sentences to users>

## 新增
## 变更
## 修复
## 其他（可选）
## 注意（可选）

---

## 变更总览（<previous tag> → <this tag>）
```

The section order is fixed; omit empty sections. The overview is chronological,
strips hashes, and filters `chore(release)` and merge lines. Compare the remote
body with local notes after publishing.

## 7. Signing

The updater executable and update manifest are signed with Minisign. The
workflow reads `MINISIGN_PRIVATE_KEY` and `MINISIGN_PASSWORD` from repository
secrets and runs `desktop/cmd/sign`; no local `minisign` CLI is needed. Clients
verify against the public key baked into the desktop binary and the repository
anchor; a release signed with another key will be rejected.

Authenticode signing is **not** configured; Windows SmartScreen warns on first
run until an OV/EV certificate is added.

## 8. Reference

### Release contents

| Asset | Notes |
| --- | --- |
| `Reasonix-windows-amd64-portable.exe` | Portable, self-updating build |
| `Reasonix-windows-amd64-portable.exe.minisig` | Minisign signature for the updater artifact |
| `Reasonix-windows-amd64-installer.exe` | NSIS installer |
| `reasonix-cli-windows-amd64.exe` | Standalone CLI |
| `latest.json` | Update manifest for this tag |

Every release also writes `latest.json` and `versions.json` to the fixed
`wails-latest` anchor release; that anchor is never a GitHub Latest Release.
The update panel lists the five most recent versions plus up to three stable
ones; prerelease tags use the `beta` channel, stable tags use `stable`.

### Tag convention

`vMAJOR.MINOR.PATCH` for a stable release, `vMAJOR.MINOR.PATCH-beta.N` for a
pre-release. Exactly three numeric segments are required: the NSIS installer
derives `VIProductVersion` from `${version}.0`, so a four-segment tag such as
`v0.1.0.1` fails the build. A `-beta.N` suffix is stripped before NSIS
(`desktop-build.sh`), so `v0.1.0-beta.1` builds as `0.1.0`.

### Workflows

`release.yml` (`Release`) creates the tag and draft; `build-release-windows.yml`
(`Build release Windows`) builds, signs, uploads and updates the anchor.
