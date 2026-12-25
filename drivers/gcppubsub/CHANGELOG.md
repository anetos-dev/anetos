# Changelog

Changes to the `drivers/gcppubsub` module. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/); versions are
tagged `drivers/gcppubsub/vX.Y.Z`. The framework's own changes are in the
[root CHANGELOG](../../CHANGELOG.md).

## [Unreleased]

### Changed
- Indirect dependencies updated (`cloud.google.com/go/auth` v0.24.8;
  #38, DEP4).

## [0.9.1] - 2026-12-22

Released with the framework's v0.9.1.

### Changed
- `cloud.google.com/go/pubsub/v2` v2.10.0 (was v2.9.0),
  `google.golang.org/api` v0.319.0 (was v0.318.0) and
  `google.golang.org/grpc` v1.86.0 (was v1.85.1) (#37, DEP3).

## [0.9.0] - 2026-12-16

Released with the framework's v0.9.0.

### Changed
- `google.golang.org/api` v0.318.0 (was v0.317.0) and
  `google.golang.org/grpc` v1.85.1 (was v1.85.0) (#34, R9).

## [0.8.0] - 2026-12-13

Released with the framework's v0.8.0. No changes of its own;
`golang.org/x/net` v0.64.0, an indirect dependency (GO-2026-7051,
GO-2026-7052; DEP2).

## [0.7.0] - 2026-12-09

Released with the framework's v0.7.0. No changes of its own; indirect
dependencies updated (Google's auth library and OpenTelemetry; DEP1).

## [0.6.0] - 2026-12-08

### Changed
- The SDK at `cloud.google.com/go/pubsub/v2` v2.9.0 (was v2.7.0), with
  `google.golang.org/api` v0.317.0 and gRPC v1.85.0 (were v0.298.0 and
  v1.83.2, held back until gRPC had a release without GO-2026-6443) (V5).

## [0.5.0] - 2026-10-25

### Changed
- `Driver` takes the module's own options: `Driver(WithClientOptions(opts...))`
  where it took the client's options (M8b-5).

### Security
- `golang.org/x/net` v0.60.0, an indirect dependency (GO-2026-6612,
  GO-2026-6617).

## [0.4.0] - 2026-10-08

Released with the framework's v0.4.0.

### Changed
- `google.golang.org/api` v0.298.0 (was v0.287.1) and its dependencies
  (Dependabot); it stays below v0.299.0, which requires gRPC 1.84
  (GO-2026-6443).

## [0.3.0] - 2026-10-07

### Security
- OpenTelemetry (an indirect dependency of the Pub/Sub client) to v1.45.0,
  for GHSA-8wmf-6v46-5gfg / CVE-2026-81870: exporter endpoints written to
  OpenTelemetry's own Info logs. The driver doesn't configure OpenTelemetry,
  so apps were only exposed if they enabled its verbose logging themselves.

## [0.2.0] - 2026-10-02

The first release, with the framework's v0.2.0.

### Added
- Google Cloud Pub/Sub broker for the `pubsub` package: `gcppubsub.Driver()`
  (`PUBSUB_DRIVER=gcp`, `PUBSUB_GCP_PROJECT`, `PUBSUB_GCP_CREATE`) and
  `gcppubsub.NewBroker`, on `cloud.google.com/go/pubsub/v2`; runs the
  `pubsub/pubsubtest` conformance suite against the `pstest` fake server
  (B7).
