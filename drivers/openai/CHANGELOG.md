# Changelog

Changes to the `drivers/openai` module. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/); versions are
tagged `drivers/openai/vX.Y.Z`. The framework's own changes are in the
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
- The SDK at `github.com/openai/openai-go/v3` v3.111.0 (was v3.108.0)
  (DEP1, Dependabot).

## [0.6.0] - 2026-12-08

### Changed
- The SDK at `github.com/openai/openai-go/v3` v3.108.0 (was v3.86.0) (V5).

## [0.5.0] - 2026-10-25

### Changed
- The SDK at `github.com/openai/openai-go/v3` v3.86.0 (was v3.71.1).
- The driver reads every `Options` value of `ai.Request.Options`, now a
  list, and ignores other drivers' (M8b-5).

## [0.4.0] - 2026-10-08

Released with the framework's v0.4.0.

### Changed
- `github.com/openai/openai-go/v3` v3.71.1 (was v3.70.0) (Dependabot).

## [0.3.0] - 2026-10-07

The first release, with the framework's v0.3.0.

### Added
- `Provider.Embed`: embeddings with the Embeddings API, for OpenAI and
  compatible servers (`dimensions` when asked); `AI_EMBEDDING_PROVIDER=openai`
  uses them with another provider's chat (S2).
- The OpenAI provider of package ai (`AI_PROVIDER=openai`) on
  openai-go, and the provider for OpenAI-compatible servers
  (`AI_PROVIDER=openai-compatible`: Ollama, vLLM, LM Studio, OpenRouter,
  Groq…): Chat Completions with text, streaming, tools, structured
  output (strict when the schema allows) and usage;
  `Options.ReasoningEffort`, `Options.Params`; `OPENAI_API_KEY`,
  `OPENAI_BASE_URL`, `OPENAI_COMPATIBLE_URL`, `OPENAI_COMPATIBLE_KEY` (A2).
