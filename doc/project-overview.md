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
