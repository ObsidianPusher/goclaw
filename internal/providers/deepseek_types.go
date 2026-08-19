package providers

// Wire types for DeepSeek API (OpenAI-compatible with reasoning_content extension)

type deepseekResponse struct {
	ID      string           `json:"id"`
	Object  string           `json:"object"`
	Created int64            `json:"created"`
	Model   string           `json:"model"`
	Choices []deepseekChoice `json:"choices"`
	Usage   *deepseekUsage   `json:"usage,omitempty"`
}

type deepseekChoice struct {
	Index        int             `json:"index"`
	Message      deepseekMessage `json:"message"`
	FinishReason string          `json:"finish_reason"`
	Logprobs     any             `json:"logprobs,omitempty"`
}

type deepseekMessage struct {
	Role             string             `json:"role"`
	Content          string             `json:"content"`
	ReasoningContent string             `json:"reasoning_content,omitempty"` // DeepSeek thinking
	Reasoning        string             `json:"reasoning,omitempty"`         // OpenAI-compatible alias
	ToolCalls        []deepseekToolCall `json:"tool_calls,omitempty"`
}

type deepseekToolCall struct {
	ID       string               `json:"id"`
	Type     string               `json:"type"` // "function"
	Function deepseekToolFunction `json:"function"`
}

type deepseekToolFunction struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"` // JSON string
}

type deepseekUsage struct {
	PromptTokens          int `json:"prompt_tokens"`
	CompletionTokens      int `json:"completion_tokens"`
	TotalTokens           int `json:"total_tokens"`
	PromptCacheHitTokens  int `json:"prompt_cache_hit_tokens,omitempty"`
	PromptCacheMissTokens int `json:"prompt_cache_miss_tokens,omitempty"`
}

// SSE streaming types

type deepseekStreamChunk struct {
	ID      string                 `json:"id"`
	Object  string                 `json:"object"` // "chat.completion.chunk"
	Created int64                  `json:"created"`
	Model   string                 `json:"model"`
	Choices []deepseekStreamChoice `json:"choices"`
	Usage   *deepseekUsage         `json:"usage,omitempty"`
}

type deepseekStreamChoice struct {
	Index        int                 `json:"index"`
	Delta        deepseekStreamDelta `json:"delta"`
	FinishReason string              `json:"finish_reason,omitempty"`
	Logprobs     any                 `json:"logprobs,omitempty"`
}

type deepseekStreamDelta struct {
	Role             string                   `json:"role,omitempty"`
	Content          string                   `json:"content,omitempty"`
	ReasoningContent string                   `json:"reasoning_content,omitempty"` // DeepSeek thinking
	Reasoning        string                   `json:"reasoning,omitempty"`         // OpenAI-compatible alias
	ToolCalls        []deepseekStreamToolCall `json:"tool_calls,omitempty"`
}

type deepseekStreamToolCall struct {
	Index    int                    `json:"index"`
	ID       string                 `json:"id,omitempty"`
	Type     string                 `json:"type,omitempty"` // "function"
	Function deepseekStreamToolFunc `json:"function"`
}

type deepseekStreamToolFunc struct {
	Name      string `json:"name,omitempty"`
	Arguments string `json:"arguments,omitempty"` // Incremental JSON string
}
