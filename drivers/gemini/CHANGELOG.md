# Changelog

Changes to the `drivers/gemini` module. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/); versions are
tagged `drivers/gemini/vX.Y.Z`. The framework's own changes are in the
[root CHANGELOG](../../CHANGELOG.md).

## [Unreleased]

### Changed
- The SDK at `google.golang.org/genai` v1.85.0 (was v1.84.0) (#38, DEP4).

## [0.9.1] - 2026-12-22

Released with the framework's v0.9.1.

### Changed
- The SDK at `google.golang.org/genai` v1.84.0 (was v1.82.0) (#37, DEP3).

## [0.9.0] - 2026-12-16

Released with the framework's v0.9.0.

### Changed
- The SDK at `google.golang.org/genai` v1.82.0 (was v1.80.0) (#34, R9).

## [0.8.0] - 2026-12-13

Released with the framework's v0.8.0. No changes of its own;
`golang.org/x/net` v0.64.0, an indirect dependency (GO-2026-7051,
GO-2026-7052; DEP2).

## [0.7.0] - 2026-12-09

### Changed
- The SDK at `google.golang.org/genai` v1.80.0 (was v1.79.1) (DEP1,
  Dependabot).

## [0.6.0] - 2026-12-08

### Changed
- The SDK at `google.golang.org/genai` v1.79.1 (was v1.76.0) (V5). The
  SDK's default API version became v1 in its v1.78.0; the driver keeps
  calling v1beta, as before, unless `ClientConfig.HTTPOptions.APIVersion`
  or `GOOGLE_GENAI_API_VERSION` names another: some models (the
  `-latest` aliases, some previews) are served on v1beta only.

### Removed
- **BREAKING:** `Options.Config`, deprecated in v0.5: use
  `Options.Params` (DR1).

## [0.5.0] - 2026-10-25

### Changed
- The SDK at `google.golang.org/genai` v1.76.0 (was v1.72.0).
- `Options.Params` changes the request's configuration, as the
  anthropic and openai drivers' `Params` (`Config`, the same, is
  deprecated until v0.6); the driver reads every `Options` value of
  `ai.Request.Options`, now a list (M8b-5).

### Security
- `golang.org/x/net` v0.60.0, an indirect dependency (GO-2026-6612,
  GO-2026-6617).

## [0.4.0] - 2026-10-08

Released with the framework's v0.4.0.

### Changed
- Indirect dependencies updated (Dependabot); the Google API client
  stays below v0.299.0, which requires gRPC 1.84 (GO-2026-6443).

## [0.3.0] - 2026-10-07

The first release, with the framework's v0.3.0.

### Added
- `Provider.Embed`: embeddings with `RETRIEVAL_DOCUMENT` and
  `RETRIEVAL_QUERY` task types and `outputDimensionality`; the usage is
  estimated (S2).
- The Gemini provider of package ai (`AI_PROVIDER=gemini`) on Google's
  Gen AI SDK: the Gemini API with text, streaming, function calls,
  structured output (`responseJsonSchema`) and usage; thought signatures
  kept as `ai.Reasoning`; `Options.ThinkingBudget`, `Options.Config`;
  retries on rate limits and server errors; `GEMINI_API_KEY`,
  `GEMINI_BASE_URL`. It requires google.golang.org/grpc v1.83.2 or
  later, for fixes the SDK's minimum lacks (A2); not v1.84.0, which has
  GO-2026-6443 and no fixed release yet.
