package tools

import (
	"fmt"
	"strings"

	"github.com/nextlevelbuilder/goclaw/internal/bus"
	"github.com/nextlevelbuilder/goclaw/internal/providers"
)

const (
	maxForLLMChars       = 4000
	condensedPreviewHead = 1200
	condensedPreviewTail = 600
)

// Result is the unified return type from tool execution.
type Result struct {
	ForLLM      string         `json:"for_llm"`                // content sent to the LLM
	ForUser     string         `json:"for_user,omitempty"`     // content shown to the user
	Silent      bool           `json:"silent"`                 // suppress user message
	IsError     bool           `json:"is_error"`               // marks error
	Async       bool           `json:"async"`                  // running asynchronously
	ErrorCode   string         `json:"error_code,omitempty"`   // machine-readable failure category
	ErrorMeta   map[string]any `json:"error_meta,omitempty"`   // structured error details for callers
	Err         error          `json:"-"`                      // internal error (not serialized)

	// Media holds media files to forward as output (e.g. images from delegation).
	Media []bus.MediaFile `json:"-"`

	// MediaPrompts maps each Media[i] index to the generation prompt that produced it.
	// Used to populate MediaRef.Prompt when the pipeline persists tool-generated images.
	// Nil means no prompt metadata available.
	MediaPrompts map[int]string `json:"-"`

	// Deliverable holds the primary work output from this tool execution.
	// Used to capture actual content (e.g. written file text, image prompt) for team
	// task results instead of relying on the LLM's summary response.
	Deliverable string `json:"-"`

	// Usage holds token usage from tools that make internal LLM calls (e.g. read_image).
	// When set, the agent loop records these on the tool span for tracing.
	Usage    *providers.Usage `json:"-"`
	Provider string           `json:"-"` // provider name (for tool span metadata)
	Model    string           `json:"-"` // model used (for tool span metadata)
}

func NewResult(forLLM string) *Result {
	return &Result{ForLLM: forLLM}
}

func SilentResult(forLLM string) *Result {
	return &Result{ForLLM: forLLM, Silent: true}
}

func ErrorResult(message string) *Result {
	return &Result{ForLLM: message, IsError: true}
}

func StructuredErrorResult(code, message string, meta map[string]any) *Result {
	return &Result{
		ForLLM:    message,
		IsError:   true,
		ErrorCode: strings.TrimSpace(code),
		ErrorMeta: meta,
	}
}

func UserResult(content string) *Result {
	return &Result{ForLLM: content, ForUser: content}
}

func AsyncResult(message string) *Result {
	return &Result{ForLLM: message, Async: true}
}

func (r *Result) WithError(err error) *Result {
	r.Err = err
	return r
}

// CondenseForLLM trims oversized tool output before it re-enters model context.
// Long raw output is expensive and increases truncation risk in later turns.
func (r *Result) CondenseForLLM() {
	if r == nil || r.IsError || r.ForLLM == "" {
		return
	}
	runes := []rune(r.ForLLM)
	if len(runes) <= maxForLLMChars {
		return
	}
	preview := previewLargeText(r.ForLLM, condensedPreviewHead, condensedPreviewTail)
	detailNote := "Full output omitted from the model context."
	switch {
	case strings.TrimSpace(r.Deliverable) != "":
		detailNote = "Full output preserved in deliverable."
	case strings.TrimSpace(r.ForUser) != "":
		detailNote = "Full output preserved for user delivery."
	}
	r.ForLLM = fmt.Sprintf("%s\n\n[tool output condensed for model context: %d chars. %s]",
		preview, len(runes), detailNote)
}

func previewLargeText(text string, headRunes, tailRunes int) string {
	runes := []rune(text)
	if len(runes) <= headRunes+tailRunes+1 {
		return text
	}
	if headRunes < 0 {
		headRunes = 0
	}
	if tailRunes < 0 {
		tailRunes = 0
	}
	head := string(runes[:headRunes])
	tail := string(runes[len(runes)-tailRunes:])
	return strings.TrimSpace(head) + "\n...\n" + strings.TrimSpace(tail)
}
