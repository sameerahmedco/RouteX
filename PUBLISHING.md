# Publish RouteX on GitHub

The current release identifier is `v0.1.0-beta.15`. The application is an unsigned beta, not a runtime-certified stable release. The repository is source-only; runtime binaries belong in GitHub Releases.

## Before public distribution

- Confirm ownership or distribution rights for the code and every asset, choose a license, and add the actual `LICENSE`. See `LICENSE-NOTICE.md`.
- Run the real Windows checklist in `manual/WINDOWS-TESTING.md`. Record portable startup and native app behavior, permission prompts, restoration, actual measurements and any compatibility limits. Do not claim measured gains without evidence.
- Consider signing the Windows executable; the beta is currently unsigned. Do not instruct customers to disable security tools.

## First release

1. Create a repository named `RouteX` under your GitHub account. Choose visibility after rights review. Extract this archive and push the **contents** of the `RouteX` directory to its `main` branch (not the enclosing directory).
   Run `python tools/check_release.py` (or `python3 tools/check_release.py`) inside the extracted folder to verify the expected source files, VERSION, README release link and release notes. The script prints the correct tag commands and makes no changes.
2. In **Settings → Pages → Build and deployment → Source**, choose **GitHub Actions**. Run **Publish RouteX product website** manually if the initial push did not deploy it. The workflow reads the repository's default branch and published releases, builds a five-page site, copies canonical documentation and deploys Pages. Public visibility of Pages depends on your plan/settings.
3. From the same checked-out commit, create and push the release tag:

   ```bash
   git tag -a v0.1.0-beta.15 -m "RouteX v0.1.0-beta.15"
   git push origin v0.1.0-beta.15
   ```

4. **Build draft product release** validates the tag, runs Go tests, Go vet, native UI logic checks, Windows cross-build, resource verification, checksum verification, site/catalog validation, Linux race checks, Windows source-level ICMP loopback and report tests, and 23-operation Windows read-only and negative-path integration test of the exact artifact. It attaches `RouteX.exe` and `RouteX.exe.sha256` to a draft prerelease with the versioned notes. It will not overwrite an existing release. If necessary run the workflow manually with the existing tag.
5. Review the draft, confirm legal rights and the Windows runtime results, then publish it as a **pre-release** using GitHub's Releases UI. The published-release event refreshes the Pages catalog; if it doesn't, run **Publish RouteX product website** manually. The homepage and release center will link to the exact published tag's assets, including prereleases (not `releases/latest`, which can skip them).
6. Verify the public site on desktop/mobile, download the executable and its optional verification checksum, verify the checksum and test on a clean Windows machine. Share the Pages URL and Releases URL from GitHub. Do not publish test claims beyond the verified scope.

## Future betas

Update `VERSION`, the README current release link and release identifier, and add `releases/<tag>.md` on `main`. Run the preflight, commit, and push a new `vX.Y.Z-beta.N` tag. Never reuse an already-published tag or silently replace its binaries. Published releases populate the Pages catalog automatically; incomplete assets are not advertised as downloads. Historical milestones on the site are informational, not invented Releases. Stable-release automation would require an intentional change to the beta-only tag gate after real device validation.

## Local preview

`python3 tools/prepare_site.py --output _site` creates the static site with guides and a source-mode catalog. The separate offline preview archive includes actual local RouteX.exe and checksum links; those binaries must not be committed to the source branch. The GitHub workflow generates the hosted catalog from published releases without browser API requests or placeholder URLs.

## Manual alternative

If Actions is unavailable, run the existing build scripts, then `python3 tools/package_release.py`. Create a draft GitHub release from an existing tag and upload both files in `dist/`. Publish after the owner review above. The Pages workflow is the recommended deployment method.
