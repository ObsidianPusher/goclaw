package orchestration

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/nextlevelbuilder/goclaw/internal/agent"
	"github.com/nextlevelbuilder/goclaw/internal/bus"
	plpkg "github.com/nextlevelbuilder/goclaw/internal/pipeline"
	"github.com/nextlevelbuilder/goclaw/internal/runstatus"
)

// ChildResult is a unified struct capturing the outcome of a child agent run,
// regardless of whether it came from v2 RunResult or v3 PipelineResult.
type ChildResult struct {
	Content      string
	Media        []bus.MediaFile
	InputTokens  int64
	OutputTokens int64
	Runtime      time.Duration
	Iterations   int
	Status       runstatus.Status
}

func (r ChildResult) Summary() string {
	status := r.Status
	if status == "" {
		status = runstatus.Completed
	}
	parts := []string{fmt.Sprintf("status=%s", status)}
	if text := strings.TrimSpace(r.Content); text != "" {
		parts = append(parts, fmt.Sprintf("summary=%q", truncateChildResult(text, 1200)))
	}
	if len(r.Media) > 0 {
		parts = append(parts, fmt.Sprintf("media=%d file(s)", len(r.Media)))
	}
	if len(parts) == 1 {
		parts = append(parts, "summary=\"(no textual output)\"")
	}
	return strings.Join(parts, "; ")
}

// CaptureFromRunResult converts an agent.RunResult (v2) to ChildResult.
func CaptureFromRunResult(r *agent.RunResult, runtime time.Duration) ChildResult {
	if r == nil {
		return ChildResult{Status: runstatus.Failed, Runtime: runtime}
	}
	var inTok, outTok int64
	if r.Usage != nil {
		inTok = int64(r.Usage.PromptTokens)
		outTok = int64(r.Usage.CompletionTokens)
	}
	status := r.Status
	if status == "" {
		status = runstatus.Completed
	}
	return ChildResult{
		Content:      r.Content,
		Media:        MediaResultToBusFiles(r.Media),
		InputTokens:  inTok,
		OutputTokens: outTok,
		Runtime:      runtime,
		Iterations:   r.Iterations,
		Status:       status,
	}
}

func truncateChildResult(s string, limit int) string {
	runes := []rune(strings.TrimSpace(s))
	if limit <= 0 || len(runes) <= limit {
		return string(runes)
	}
	return string(runes[:limit]) + "..."
}

// CaptureFromPipelineResult converts a pipeline.RunResult (v3) to ChildResult.
func CaptureFromPipelineResult(r *plpkg.RunResult, runtime time.Duration) ChildResult {
	if r == nil {
		return ChildResult{Status: runstatus.Failed, Runtime: runtime}
	}
	media := make([]bus.MediaFile, 0, len(r.MediaResults))
	for _, m := range r.MediaResults {
		// Basename preserves any sanitized stem from the producing agent's persistMedia.
		media = append(media, bus.MediaFile{Path: m.Path, MimeType: m.ContentType, Filename: filepath.Base(m.Path)})
	}
	status := r.Status
	if status == "" {
		status = runstatus.Completed
	}
	return ChildResult{
		Content:      r.Content,
		Media:        media,
		InputTokens:  int64(r.TotalUsage.PromptTokens),
		OutputTokens: int64(r.TotalUsage.CompletionTokens),
		Runtime:      runtime,
		Iterations:   r.Iterations,
		Status:       status,
	}
}
