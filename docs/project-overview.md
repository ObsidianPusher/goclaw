# GoClaw Project Overview

## Core Business Flow

- `internal/http/`: HTTP API entrypoints, including `/v1/chat/completions` and `/v1/responses`.
- `internal/agent/`: agent loop orchestration, tool iteration, reasoning policy, and session execution.
- `internal/providers/`: upstream LLM provider adapters and wire-format conversion.
- `internal/gateway/`: server bootstrap and route registration.
- `internal/store/`: persistence models plus sqlite-backed implementations.
- `ui/web/`: provider management, agent settings, and operational UI.

## Request Path For OpenAI-Compatible Calls

1. `internal/http/responses.go`: accepts `/v1/responses`, extracts the latest user message, and dispatches an agent run.
2. `internal/agent/`: resolves provider/model config and builds a `providers.ChatRequest`.
3. `internal/providers/openai_request.go`: converts internal messages/tools/options into OpenAI-compatible JSON.
4. `internal/providers/openai_http.go`: sends the final payload to the configured upstream `chat/completions` endpoint.

## 2026-08-05 Investigation Note

- Symptom: GPT proxy returned `HTTP 400` with `{"error":{"message":"Upstream request failed","type":"invalid_request_error"}}` during `iter 0 think`.
- Likely root cause: `internal/providers/openai_request.go` previously forwarded top-level `reasoning_effort` based only on the model family (`gpt-5`, `o1`, `o3`, `o4`). Third-party OpenAI-compatible proxies may reject that field even when the model name looks OpenAI-native.
- Fix direction: only send `reasoning_effort` to native `api.openai.com` endpoints; preserve the existing Gemini-specific forwarding path because Gemini needs explicit reasoning control on compatible routes.
- Fast verification target: `go test ./internal/providers -run TestBuildRequestBody_ReasoningEffortOpenAIOnly|TestBuildRequestBody_GeminiForwardsReasoningEffort`.

## 2026-08-05 API2CN Responses Note

- `https://api.api2cn.com/chat/completions` is not the API endpoint; it returns the website HTML. The valid chat-completions route is `https://api.api2cn.com/v1/chat/completions`.
- `https://api.api2cn.com/responses` and `https://api.api2cn.com/v1/responses` both require Bearer API-key auth and behave like OpenAI Responses API endpoints.
- GoClaw now supports `settings.wire_api = "responses"` on `openai_compat` providers to route API-key traffic through a dedicated Responses provider instead of the legacy `chat/completions` serializer.
- OpenAI-compatible streaming now fails fast when an upstream returns `200` without any SSE events, so misconfigured `api_base` values no longer silently produce blank replies.

## 2026-08-05 API2CN Responses Fix Follow-Up

- Root cause was not just the endpoint. GoClaw previously reused the ChatGPT OAuth/Codex Responses body builder for API-key `openai_compat` `wire_api=responses` traffic.
- The API-key Responses path now has its own request serializer:
  - message content is serialized as Responses-style `input_text` / `input_image` parts,
  - assistant history no longer uses Codex-only output-item input shapes,
  - reasoning effort is normalized before sending (`xhigh` downgrades to `high`; `off`/`none` are omitted).
- The Responses provider now supports both `text/event-stream` and plain JSON bodies. If a proxy buffers or ignores streaming, normal chat/verify still succeeds instead of failing with a blank no-event response.
- `/v1/providers/{id}/models` now normalizes OpenAI-compatible bases to `/v1/models`, including bare hosts and mispointed `/responses` or `/chat/completions` URLs, so API2CN-style hosts can enumerate models again.
