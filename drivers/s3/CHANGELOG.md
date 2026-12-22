# Changelog

Changes to the `drivers/s3` module. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/); versions are
tagged `drivers/s3/vX.Y.Z`. The framework's own changes are in the
[root CHANGELOG](../../CHANGELOG.md).

## [Unreleased]

## [0.9.1] - 2026-12-22

Released with the framework's v0.9.1.

### Changed
- Indirect dependencies updated (`golang.org/x/net` v0.65.0,
  `golang.org/x/tools` v0.54.0; #37, DEP3).

## [0.9.0] - 2026-12-16

Released with the framework's v0.9.0. No changes of its own; indirect
dependencies updated (`golang.org/x/crypto` v0.61.0, `golang.org/x/text`
v0.45.0, `golang.org/x/sys` v0.51.0, `golang.org/x/tools` v0.53.0; R9).

## [0.8.0] - 2026-12-13

Released with the framework's v0.8.0.

### Changed
- `github.com/klauspost/compress` v1.20.2 (was v1.19.2) and
  `golang.org/x/net` v0.64.0 (GO-2026-7051, GO-2026-7052), indirect
  dependencies (#33, DEP2, R8).

## [0.7.0] - 2026-12-09

Released with the framework's v0.7.0. No changes of its own; indirect
dependencies updated (`golang.org/x/crypto` v0.60.0), and the tests' S3
fake at `gofakes3` v1.4.0 (DEP1).

## [0.6.0] - 2026-12-08

### Changed
- The client at `github.com/minio/minio-go/v7` v7.4.1 (was v7.3.0) (V5).

### Removed
- **BREAKING:** `Transport` and `Backend.SignedURL`, deprecated in v0.5:
  use `WithTransport` and `Backend.TemporaryURL` (DR1).

## [0.5.0] - 2026-10-25

### Changed
- `Option` no longer exposes the MinIO client's options (a function of
  `*minio.Options`): `WithTransport` (was `Transport`, deprecated until
  v0.6) is the option there is. `Backend.TemporaryURL` implements
  `storage.TemporaryURLBackend` (was `SignedURL`, deprecated until v0.6)
  (M8b-5).

### Security
- `golang.org/x/net` v0.60.0, an indirect dependency (GO-2026-6612,
  GO-2026-6617).

## [0.4.0] - 2026-10-08

Released with the framework's v0.4.0.

### Changed
- Indirect dependencies updated (Dependabot).

## [0.3.0] - 2026-10-07

No changes of its own; released with the framework's v0.3.0.

## [0.2.0] - 2026-10-02

The first release, with the framework's v0.2.0.

### Added
- S3 and S3-compatible backend for the `storage` package: `s3.Driver()`
  (`STORAGE_DRIVER=s3`, `STORAGE_S3_BUCKET`, `_REGION`, `_ENDPOINT`,
  `_ACCESS_KEY`, `_SECRET_KEY`, `_PATH_STYLE`, `_PREFIX`) and `s3.New`,
  on github.com/minio/minio-go/v7; presigned temporary URLs; runs the
  `storage/storagetest` conformance suite against an in-process fake and,
  with `ANETOS_TEST_S3_URL`, a real server (B10).
