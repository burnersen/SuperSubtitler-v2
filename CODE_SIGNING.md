# Code signing policy

> **Status:** `SuperSubtitler-v2.exe` is not code signed yet. Free code signing
> through the [SignPath Foundation](https://signpath.org) is planned as soon as
> SuperSubtitler-v2 is known well enough to qualify. Everything for it is prepared, and
> this policy already describes how it will work. Every release says in its
> text whether its files are signed.
>
> Once signing is active: free code signing provided by
> [SignPath.io](https://about.signpath.io), certificate by
> [SignPath Foundation](https://signpath.org).

## What is signed

Only `SuperSubtitler-v2.exe`, built from the source code in this repository by the
[release workflow](.github/workflows/release.yml) on GitHub-hosted runners.
Nothing that was built elsewhere is signed with this certificate. Every
signing request is approved by hand, release by release.

The speech engine (whisper.cpp, built from its exact source by `.github/workflows/engine.yml`), FFmpeg and the speech models are downloaded on first use. Programs of other projects that SuperSubtitler-v2 downloads are never
signed by this project; they stay exactly as their projects published them.

The file properties of the signed exe name the product `SuperSubtitler-v2` and the
version of the release; SignPath refuses to sign a file that does not match.

## Team roles

| Role | Who |
| ---- | --- |
| Committers and reviewers | [burnersen](https://github.com/burnersen) |
| Approvers | [burnersen](https://github.com/burnersen) |

Changes from anybody else (pull requests) are reviewed by a committer before
they are merged. All team members use multi-factor authentication for GitHub
and for SignPath.

## Privacy policy

This program will not transfer any information to other networked systems
unless specifically requested by the user or the person installing or
operating it.

What SuperSubtitler-v2 does on the network, and only for that:

- The first time it is needed, the download of the speech engine, FFmpeg and the speech models: from this repository's release `runtime` first, then from their original source, each checked by size and SHA-256.
- The check for a new version, only when you press the button.

There is no telemetry, no update check unless you start one, no account and
no advertising.

## Changes to your files

Results go into new files next to the video (or into the folder you choose); your originals are never changed.

## Verifying a download

- **Checksums:** every release has `SHA256SUMS.txt`. In PowerShell:
  `Get-FileHash SuperSubtitler-v2.exe` and compare.
- **Signature** (once active): right-click `SuperSubtitler-v2.exe` > *Properties* >
  *Digital Signatures*. A signed release shows *SignPath Foundation*.
- **Build it yourself:** see [Building it yourself](MANUAL.md#-building-it-yourself).

## Reporting a problem

If you think a signed file of this project does something it should not,
please open an [issue](https://github.com/burnersen/SuperSubtitler-v2/issues).
Signed files that break these rules can also be reported to the
[SignPath Foundation](https://signpath.org).
