# Changelog

Changes to the `drivers/sqlite` module. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/); versions are
tagged `drivers/sqlite/vX.Y.Z`. The framework's own changes are in the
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
- The driver at `modernc.org/sqlite` v1.64.0 (was v1.63.0) (DEP1,
  Dependabot).

## [0.6.0] - 2026-12-08

### Changed
- The driver at `modernc.org/sqlite` v1.63.0 (was v1.60.1) (V5).

## [0.5.0] - 2026-10-25

### Removed
- **BREAKING:** `DSN`, which no app used (M8b-5).

## [0.4.0] - 2026-10-08

Released with the framework's v0.4.0; no changes.

## [0.3.0] - 2026-10-07

### Added
- The driver registers `anetos_vec_distance_cosine`, the cosine distance
  of two vectors stored as little-endian float32s, for vector search
  (S2).

### Changed
- Connections refuse double-quoted string literals (`_dqs=0`): `"x"` is
  an identifier only, as in the SQL standard (M7).

## [0.2.0] - 2026-10-02

Released with the framework's v0.2.0.

### Added
- Its conformance tests (`db/dbtest`) also cover the database cache,
  session and queue stores (B1, B2, B5).

## [0.1.0] - 2026-09-30

### Added
- SQLite through modernc.org/sqlite (pure Go, no C compiler): file and in-memory databases (one connection for `:memory:`), WAL and foreign keys on, busy timeout, UTC text times (F7).
- Runs the `db/dbtest` conformance suite, and an `anetostest` app test
  (F7, F8, F12).
