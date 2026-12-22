# Changelog

Changes to the `drivers/anthropic` module. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/); versions are
tagged `drivers/anthropic/vX.Y.Z`. The framework's own changes are in the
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

Released with the framework's v0.7.0. No changes of its own; indirect
dependencies updated (`golang.org/x/crypto` v0.60.0; DEP1).

## [0.6.0] - 2026-12-08

Released with the framework's v0.6.0; no changes.

## [0.5.0] - 2026-10-25

### Changed
- The SDK at `github.com/anthropics/anthropic-sdk-go` v1.84.0 (was v1.78.0).
- The driver reads every `Options` value of `ai.Request.Options`, now a
  list, and ignores other drivers' (M8b-5).

## [0.4.0] - 2026-10-08

Released with the framework's v0.4.0; no changes.

## [0.3.0] - 2026-10-07

The first release, with the framework's v0.3.0.

### Added
- The Anthropic provider of package ai (`AI_PROVIDER=anthropic`) on
  anthropic-sdk-go: the Messages API with text, streaming, tools,
  structured output (`output_config`) and usage; extended thinking
  (`Options.ThinkingBudget`) kept as `ai.Reasoning`; `Options.Params`
  for the rest; `ANTHROPIC_API_KEY`, `ANTHROPIC_BASE_URL` (A2).
