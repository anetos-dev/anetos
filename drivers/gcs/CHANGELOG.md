# Changelog

Changes to the `drivers/gcs` module. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/); versions are
tagged `drivers/gcs/vX.Y.Z`. The framework's own changes are in the
[root CHANGELOG](../../CHANGELOG.md).

## [Unreleased]

### Changed
- `cloud.google.com/go/auth` v0.24.8 (was v0.24.7) (#38, DEP4).

## [0.9.1] - 2026-12-22

Released with the framework's v0.9.1.

### Changed
- `cloud.google.com/go/storage` v1.72.0 (was v1.71.1),
  `google.golang.org/api` v0.319.0 (was v0.318.0) and
  `cloud.google.com/go/auth` v0.24.7 (was v0.24.6) (#37, DEP3).

## [0.9.0] - 2026-12-16

Released with the framework's v0.9.0.

### Changed
- `google.golang.org/api` v0.318.0 (was v0.317.0) and
  `cloud.google.com/go/auth` v0.24.6 (was v0.24.5) (#34, R9).

## [0.8.0] - 2026-12-13

Released with the framework's v0.8.0. No changes of its own;
`golang.org/x/net` v0.64.0, an indirect dependency (GO-2026-7051,
GO-2026-7052; DEP2).

## [0.7.0] - 2026-12-09

### Changed
- `cloud.google.com/go/auth` v0.24.5 (was v0.24.4) (DEP1, Dependabot).

## [0.6.0] - 2026-12-08

### Changed
- The SDK at `cloud.google.com/go/storage` v1.71.1 (was v1.69.0), with
  `google.golang.org/api` v0.317.0 (was v0.298.0) and
  `github.com/go-jose/go-jose/v4` v4.1.6, an indirect dependency
  (GHSA-mgcc-cww5-fp2q) (V5).

### Removed
- **BREAKING:** `ClientOptions` and `Backend.SignedURL`, deprecated in
  v0.5: use `WithClientOptions` and `Backend.TemporaryURL` (DR1).

## [0.5.0] - 2026-10-25

### Changed
- `WithClientOptions` (was `ClientOptions`), and
  `Backend.TemporaryURL`, which implements `storage.TemporaryURLBackend`
  (was `SignedURL`); the old names are deprecated until v0.6 (M8b-5).

### Security
- `golang.org/x/net` v0.60.0, an indirect dependency (GO-2026-6612,
  GO-2026-6617).

## [0.4.0] - 2026-10-08

Released with the framework's v0.4.0.

### Changed
- `google.golang.org/api` v0.298.0 (was v0.293.0),
  `cloud.google.com/go/auth` v0.24.0 and their dependencies
  (Dependabot); the API client stays below v0.299.0, which requires
  gRPC 1.84 (GO-2026-6443).

## [0.3.0] - 2026-10-07

The first release, with the framework's v0.3.0.

### Added
- Google Cloud Storage backend for the `storage` package: `gcs.Driver()`
  (`STORAGE_DRIVER=gcs`, `STORAGE_GCS_BUCKET`, `_PREFIX`,
  `_CREDENTIALS_FILE`, `_CREDENTIALS`, `_SIGNER`) and `gcs.New`, on
  cloud.google.com/go/storage; Application Default Credentials by
  default; V4 signed temporary URLs, signed by a service account key or
  the IAM API; objects stored gzip-compressed read decompressed;
  `STORAGE_EMULATOR_HOST` for an emulator; runs the
  `storage/storagetest` conformance suite against fake-gcs-server in
  process and, with `ANETOS_TEST_GCS_BUCKET`, a real bucket (G1).
