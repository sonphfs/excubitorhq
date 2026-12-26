# Verify a release

This page shows how to check that a file or a container image you downloaded was built by the release workflow of this project and was not changed afterwards.

> There is no release yet. The commands passed on a rehearsal release on 2026-12-24 ([record](../RELEASING.md#result-of-2026-12-24)). Those for the [image](#verify-the-image) have not run against a real image yet.

## What you need

- [cosign](https://docs.sigstore.dev/cosign/system_config/installation/) version 3 or later.
- The GitHub CLI [`gh`](https://cli.github.com/), signed in to any GitHub account. It is needed only for step 3.
- From the Release page, in one directory: the archive for your system, `excubitor_<number>_checksums.txt` and `excubitor_<number>_checksums.txt.sigstore.json`.

The commands below are for version 0.1.0 on Linux amd64. Replace the version and the archive name with yours.

## Steps

**1. Check who signed the checksum file.**

```sh
cosign verify-blob \
  --bundle excubitor_0.1.0_checksums.txt.sigstore.json \
  --certificate-identity-regexp '^https://github\.com/sonphfs/excubitorhq/\.github/workflows/release\.yml@refs/tags/v' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  excubitor_0.1.0_checksums.txt
```

Expected output: `Verified OK`. The file was signed by the release workflow of this repository, running on a `v*` tag.

**2. Check your archive against the checksum file.**

On Linux:

```sh
sha256sum --check --ignore-missing excubitor_0.1.0_checksums.txt
```

On macOS:

```sh
shasum -a 256 --check --ignore-missing excubitor_0.1.0_checksums.txt
```

On Windows, in PowerShell, compare the result by eye with the line of your archive in the checksum file:

```powershell
Get-FileHash excubitor_0.1.0_windows_amd64.zip -Algorithm SHA256
```

Expected output on Linux and macOS: the name of your archive, then `OK`.

**3. Check where the archive was built.**

```sh
gh attestation verify excubitor_0.1.0_linux_amd64.tar.gz \
  --repo sonphfs/excubitorhq \
  --signer-workflow sonphfs/excubitorhq/.github/workflows/release.yml
```

Expected result: exit status 0. The provenance names this repository and its release workflow.

## Verify the image

You need the same `cosign` and `gh`, and no files. Replace the version with yours.

**1. Check who signed the image.**

```sh
cosign verify \
  --certificate-identity-regexp '^https://github\.com/sonphfs/excubitorhq/\.github/workflows/release\.yml@refs/tags/v' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  ghcr.io/sonphfs/excubitorhq:v0.2.0
```

Expected result: exit status 0. The output names the digest that was signed, as `docker-manifest-digest`.

**2. Check where the image was built.**

```sh
gh attestation verify oci://ghcr.io/sonphfs/excubitorhq:v0.2.0 \
  --repo sonphfs/excubitorhq \
  --signer-workflow sonphfs/excubitorhq/.github/workflows/release.yml
```

Expected result: exit status 0.

**3. Run what you checked.** Use the digest of step 1 from now on: `ghcr.io/sonphfs/excubitorhq:v0.2.0@sha256:<digest>`. The signature belongs to the digest, not to the tag.

The image holds the same binary as the Linux archives. Its base is an image of the [distroless](https://github.com/GoogleContainerTools/distroless) project; the `Dockerfile` of the release names its digest.

## If a step fails

Do not run the binary or the image. Download the files again and repeat the steps. If an official release still fails, report it privately as described in [SECURITY.md](../SECURITY.md).

## What a pass does not show

- It does not show that the code is free of defects or vulnerabilities.
- It says how the file was built, not that anyone reviewed the code.
- The project claims SLSA Build L2 and nothing higher ([details](openssf.md#build-provenance)).
