# Changelog

Changes to the `drivers/mysql` module. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/); versions are
tagged `drivers/mysql/vX.Y.Z`. The framework's own changes are in the
[root CHANGELOG](../../CHANGELOG.md).

## [Unreleased]

## [0.9.1] - 2026-12-22

Released with the framework's v0.9.1. No changes of its own.

## [0.9.0] - 2026-12-16

Released with the framework's v0.9.0. No changes of its own; indirect
dependencies updated (`golang.org/x/crypto` v0.61.0, `golang.org/x/text`
v0.45.0, `golang.org/x/sys` v0.51.0; R9).

## [0.8.0] - 2026-12-13

Released with the framework's v0.8.0. No changes of its own.

## [0.7.0] - 2026-12-09

### Changed
- The driver at `github.com/go-sql-driver/mysql` v1.11.0 (was v1.10.2)
  (DEP1, Dependabot).

## [0.6.0] - 2026-12-08

### Changed
- The driver at `github.com/go-sql-driver/mysql` v1.10.2 (was v1.10.1) (V5).

## [0.5.0] - 2026-10-25

### Removed
- **BREAKING:** `DSN`, which no app used (and which returned the password in plain
  text) (M8b-5).

## [0.4.0] - 2026-10-08

Released with the framework's v0.4.0; no changes.

## [0.3.0] - 2026-10-07

### Added
- TLS from `DB_TLS` for connections built from `DB_HOST`: `verify`
  (`tls=true`, or a configuration with `DB_TLS_CA`'s authorities), the
  default for a remote host; `skip-verify`; `none`, the default for this
  machine. Before, connections had no TLS (M7, D246).
- `Driver().InspectURL` reads a `DB_URL`'s host and TLS mode for the
  `doctor` command (M7, D245).
- On MariaDB 11.7+, each session sets `mhnsw_ef_search` to 1000, so vector
  searches get their candidates under selective filters (MariaDB's
  default is 20); MySQL ignores it (S2, D182).

## [0.2.0] - 2026-10-02

Released with the framework's v0.2.0.

### Added
- Its conformance tests (`db/dbtest`) also cover the database cache,
  session and queue stores (B1, B2, B5).

## [0.1.0] - 2026-09-30

### Added
- MySQL and MariaDB through go-sql-driver/mysql: DSN from `DB_*` or `DB_URL` with `parseTime`, UTC and found-rows settings, named-lock migrations; tested on MySQL 8.0 and MariaDB 10.11 (F7).
- Runs the `db/dbtest` conformance suite, and an `anetostest` app test
  (F7, F8, F12).
