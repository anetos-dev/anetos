# Changelog

Changes to the `plugins/postmark` module. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/); versions are
tagged `plugins/postmark/vX.Y.Z`. The framework's own changes are in the
[root CHANGELOG](../../CHANGELOG.md).

## [Unreleased]

## [0.9.1] - 2026-12-22

Released with the framework's v0.9.1. No changes of its own.

## [0.9.0] - 2026-12-16

### Changed
- Works with Anetos v0.9 too (`Requires`: `>= v0.2.0, < v0.10.0`);
  indirect dependencies updated (`golang.org/x/crypto` v0.61.0,
  `golang.org/x/text` v0.45.0, `golang.org/x/sys` v0.51.0; R9).

## [0.8.0] - 2026-12-13

### Changed
- Works with Anetos v0.8 too (`Requires`: `>= v0.2.0, < v0.9.0`).

## [0.7.0] - 2026-12-09

### Changed
- Works with Anetos v0.7 too (`Requires`: `>= v0.2.0, < v0.8.0`).

## [0.6.0] - 2026-12-08

### Changed
- Works with Anetos v0.6 too (`Requires`: `>= v0.2.0, < v0.7.0`).

### Removed
- **BREAKING:** `BaseURL`, `HTTPClient` and `Stream`, deprecated in
  v0.5: use `WithBaseURL`, `WithHTTPClient` and `WithStream` (DR1).

## [0.5.0] - 2026-10-25

### Changed
- `WithBaseURL`, `WithHTTPClient` and `WithStream` (were `BaseURL`,
  `HTTPClient` and `Stream`, deprecated until v0.6) (M8b-5).
- `Event`, the webhook's part the plugin reads, is unexported: nothing
  took or returned it (M8b-5).
- Works with Anetos v0.5 too (`Requires`: `>= v0.2.0, < v0.6.0`).

## [0.4.0] - 2026-10-08

### Changed
- Works with Anetos v0.4 too (`Requires`: `>= v0.2.0, < v0.5.0`).

## [0.3.0] - 2026-10-07

### Changed
- Works with Anetos v0.3 (`Requires`: `>= v0.2.0, < v0.4.0`).

## [0.2.0] - 2026-10-02

The first release, with the framework's v0.2.0.

### Added
- Postmark transport for the `mailer` package: `postmark.Driver()`
  (`MAIL_DRIVER=postmark`, `MAIL_POSTMARK_TOKEN`, `MAIL_POSTMARK_STREAM`)
  and `postmark.NewTransport`, on Postmark's HTTP API with the standard
  library only (B9).
- The plugin, `postmark.Plugin()`, for `anetos add`: the webhook
  `POST /postmark/webhook` (basic auth from `POSTMARK_WEBHOOK_USER` and
  `POSTMARK_WEBHOOK_PASSWORD`), the job `postmark:webhook`, the table
  `postmark_suppressions`, `postmark.Suppressed`, and the commands
  `postmark:suppressions` and `postmark:unsuppress` (B11).
- A README: what the plugin adds, sending through Postmark, the webhook
  (v0.2 checks).

### Changed
- The module moved from `drivers/postmark` (B11).
