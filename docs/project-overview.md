# Project Overview

`docs/project-overview.md` is the fast-entry document for repository work.
It should stay short, point to the canonical docs, and record only the latest
high-signal implementation changes that affect where to read or debug.

---

## 1. Read Order

When starting work, use this order first:

1. `docs/project-overview.md`
2. `docs/codebase-summary.md`
3. Topic doc for the subsystem you are touching
4. Concrete code path in `internal/` or `ui/`

Canonical references:

| Need | Primary Doc |
|------|-------------|
| Overall architecture | `docs/00-architecture-overview.md` |
| Provider system | `docs/02-providers.md` |
| HTTP API surface | `docs/18-http-api.md` |
| Store / schema model | `docs/06-store-data-model.md` |
| Multi-tenant rules | `docs/23-multi-tenant-architecture.md` |
| Extended thinking / reasoning | `docs/12-extended-thinking.md` |

---

## 2. Code Entry Map

| Area | Start Here | Then Trace |
|------|------------|------------|
| Agent execution | `internal/agent/` | `internal/pipeline/`, `internal/tools/`, `internal/providers/` |
| Provider CRUD / verify / models | `internal/http/providers.go` | `internal/http/provider_models*.go`, `internal/providers/`, `internal/store/` |
| OpenAI-compatible request shaping | `internal/providers/openai_request.go` | `internal/providers/openai_http.go`, `internal/providers/openai_chat.go` |
| Responses API path | `internal/providers/openai_responses.go` | `internal/http/providers.go`, `internal/store/provider_wire.go` |
| ChatGPT OAuth / Codex | `internal/providers/codex*.go` | `internal/http/providers.go`, `internal/http/providers_codex_pool_activity.go` |
| Web provider settings UI | `ui/web/src/pages/providers/` | `ui/web/src/types/provider.ts`, `ui/web/src/schemas/provider.schema.ts` |
| Chat media display | `ui/web/src/components/chat/` | `ui/web/src/adapters/chat-message.adapter.ts`, `internal/agent/loop_input_media.go`, `internal/gateway/methods/chat.go` |

---

## 3. Current Provider Routing Rules

### OpenAI-compatible `chat/completions`

- Main request serializer: `internal/providers/openai_request.go`
- Native OpenAI-only extras must be gated carefully
- Third-party OpenAI-compatible gateways may reject OpenAI-specific fields even if the model name looks OpenAI-native

### OpenAI-compatible `responses`

- Enabled through provider `settings.wire_api = "responses"`
- Runtime registration switch lives in `internal/http/providers.go`
- Persisted transport setting parser lives in `internal/store/provider_wire.go`
- API-key Responses provider lives in `internal/providers/openai_responses.go`
- This path is separate from ChatGPT OAuth Codex and must not reuse Codex-only assumptions

### ChatGPT OAuth / Codex Responses

- Uses `internal/providers/codex.go` and `internal/providers/codex_build.go`
- Targets ChatGPT OAuth backend semantics, not generic API-key OpenAI-compatible gateways

---

## 4. Recent High-Signal Changes

### 2026-08-05: OpenAI proxy reasoning guard

Problem:
- Some GPT proxy / OpenAI-compatible gateways returned `HTTP 400` when GoClaw forwarded top-level `reasoning_effort` just because the model family looked like `gpt-5` / `o*`

Current behavior:
- `reasoning_effort` stays gated to native OpenAI endpoints
- Gemini-compatible routes keep their explicit mapping path because they need reasoning control on compatible endpoints

Primary files:
- `internal/providers/openai_request.go`
- `internal/providers/openai_chat.go`

### 2026-08-05: API2CN Responses API support

Problem:
- `https://api.api2cn.com/chat/completions` is not a valid API route
- `openai_compat + wire_api=responses` previously behaved like a partial Codex clone
- Responses verification could fail with no useful feedback when the upstream returned HTML or buffered JSON instead of SSE

Current behavior:
- `openai_compat` providers can explicitly choose `wire_api = "responses"`
- API-key Responses requests now use a dedicated serializer
- Responses streaming supports both SSE and plain JSON fallback
- Provider model enumeration normalizes mispointed bases to `/v1/models`

Primary files:
- `internal/providers/openai_responses.go`
- `internal/providers/openai_responses_test.go`
- `internal/http/provider_models_fetch.go`
- `internal/http/provider_models_test.go`
- `internal/http/providers.go`
- `internal/store/provider_wire.go`
- `ui/web/src/pages/providers/`

### 2026-08-05: User attachment gallery on chat messages

Problem:
- User messages with uploaded images or attachments could show only `<media:*>`-derived “attached” badges without rendering the actual gallery/card

Current behavior:
- Current-turn persisted `mediaRefs` are attached back to the last user message during input-media enrichment
- v3 pipeline flush now persists the enriched current-turn user message instead of falling back to bare `req.Message`
- History replay can therefore reconstruct `mediaItems`, and the Web chat bubble renders `MediaGallery` instead of only placeholder badges

Primary files:
- `internal/agent/loop_input_media.go`
- `internal/agent/loop_pipeline_callbacks.go`
- `internal/agent/media_test.go`
- `internal/agent/loop_pipeline_callbacks_test.go`
- `docs/chat-media-display.md`

---

## 5. Practical Debug Checklist

### Provider verify fails

Check in order:

1. `internal/http/providers_verify.go`
2. In-memory registration in `internal/http/providers.go`
3. Provider-specific request builder in `internal/providers/`
4. Base URL normalization and actual upstream endpoint shape

### Models cannot load

Check in order:

1. `internal/http/provider_models.go`
2. `internal/http/provider_models_fetch.go`
3. Stored `api_base`
4. Whether the provider expects `/v1/models`, `/models`, or a static catalog path

### Thinking / reasoning settings break a provider

Check in order:

1. `internal/agent/loop_pipeline_callbacks.go`
2. `internal/providers/reasoning_resolution.go`
3. Provider wire serializer
4. Whether the target endpoint is native OpenAI, Gemini-compatible, or a third-party proxy

---

## 6. Maintenance Rule

Keep this file as an index and recent-change locator.
Do not duplicate full architecture, protocol, or subsystem documentation here.
If a topic becomes stable and larger than a short summary, move the detail into
its canonical numbered doc and leave only the pointer here.
