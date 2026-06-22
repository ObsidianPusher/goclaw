package memory

import (
	"crypto/sha256"
	"fmt"
	"strings"
)

// ContentHash returns a short SHA256 hex digest of the content (first 16 bytes).
func ContentHash(text string) string {
	h := sha256.Sum256([]byte(text))
	return fmt.Sprintf("%x", h[:16])
}

// TextChunk is a chunk of text with line number metadata.
type TextChunk struct {
	Text      string
	StartLine int
	EndLine   int
}

type semanticBlock struct {
	Lines     []string
	StartLine int
	EndLine   int
}

// ChunkText splits text into chunks at paragraph boundaries with optional overlap.
// Each chunk includes its starting line number in the source file.
// When overlap > 0, trailing lines from the previous chunk are prepended to the next chunk
// so that context at chunk boundaries is preserved for semantic search.
func ChunkText(text string, maxChunkLen, overlap int) []TextChunk {
	if maxChunkLen <= 0 {
		maxChunkLen = 1000
	}
	if overlap < 0 {
		overlap = 0
	}
	if overlap >= maxChunkLen/2 {
		overlap = maxChunkLen / 2
	}

	lines := strings.Split(text, "\n")
	blocks := buildSemanticBlocks(lines)
	if len(blocks) == 0 {
		return nil
	}

	var chunks []TextChunk
	var current strings.Builder
	startLine := blocks[0].StartLine
	endLine := 0

	var overlapLines []string
	overlapStartLine := 0

	flush := func() {
		content := strings.TrimSpace(current.String())
		if content != "" {
			chunks = append(chunks, TextChunk{
				Text:      content,
				StartLine: startLine,
				EndLine:   endLine,
			})
		}

		overlapLines = nil
		overlapStartLine = 0
		if overlap > 0 && endLine > 0 {
			charCount := 0
			for j := endLine - 1; j >= startLine-1 && j >= 0; j-- {
				lineLen := len(lines[j])
				if charCount+lineLen > overlap {
					break
				}
				charCount += lineLen + 1
				overlapLines = append(overlapLines, lines[j])
				overlapStartLine = j + 1
			}
			for left, right := 0, len(overlapLines)-1; left < right; left, right = left+1, right-1 {
				overlapLines[left], overlapLines[right] = overlapLines[right], overlapLines[left]
			}
		}

		current.Reset()
		if len(overlapLines) > 0 {
			startLine = overlapStartLine
			for k, ol := range overlapLines {
				if k > 0 {
					current.WriteString("\n")
				}
				current.WriteString(ol)
			}
		} else {
			startLine = endLine + 1
		}
	}

	appendBlock := func(block semanticBlock) {
		if current.Len() > 0 {
			current.WriteString("\n")
		}
		current.WriteString(strings.Join(block.Lines, "\n"))
		endLine = block.EndLine
	}

	for _, block := range blocks {
		blockText := strings.Join(block.Lines, "\n")
		if current.Len() > 0 && current.Len()+1+len(blockText) > maxChunkLen {
			flush()
			if startLine <= 0 {
				startLine = block.StartLine
			}
		}
		if current.Len() == 0 {
			startLine = block.StartLine
		}
		appendBlock(block)
		if current.Len() >= maxChunkLen {
			flush()
		}
	}

	if current.Len() > 0 {
		flush()
	}

	return chunks
}

func buildSemanticBlocks(lines []string) []semanticBlock {
	var blocks []semanticBlock
	var current []string
	startLine := 0
	inCodeFence := false

	flush := func(endLine int) {
		if len(current) == 0 {
			return
		}
		text := strings.TrimSpace(strings.Join(current, "\n"))
		if text == "" {
			current = nil
			startLine = 0
			return
		}
		copied := append([]string(nil), current...)
		blocks = append(blocks, semanticBlock{
			Lines:     copied,
			StartLine: startLine,
			EndLine:   endLine,
		})
		current = nil
		startLine = 0
	}

	for i, line := range lines {
		lineNum := i + 1
		trimmed := strings.TrimSpace(line)
		if startLine == 0 {
			startLine = lineNum
		}

		if isCodeFenceLine(trimmed) {
			if len(current) > 0 && !inCodeFence {
				flush(lineNum - 1)
				startLine = lineNum
			}
			current = append(current, line)
			inCodeFence = !inCodeFence
			if !inCodeFence {
				flush(lineNum)
			}
			continue
		}

		if inCodeFence {
			current = append(current, line)
			continue
		}

		if isHeadingLine(trimmed) {
			flush(lineNum - 1)
			startLine = lineNum
			current = append(current, line)
			continue
		}

		if trimmed == "" {
			current = append(current, line)
			flush(lineNum)
			continue
		}

		if isListLine(trimmed) && len(current) > 0 && !allListLines(current) {
			flush(lineNum - 1)
			startLine = lineNum
		}
		current = append(current, line)
	}

	flush(len(lines))
	return blocks
}

func isHeadingLine(trimmed string) bool {
	return strings.HasPrefix(trimmed, "#")
}

func isCodeFenceLine(trimmed string) bool {
	return strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~")
}

func isListLine(trimmed string) bool {
	if trimmed == "" {
		return false
	}
	if strings.HasPrefix(trimmed, "- ") || strings.HasPrefix(trimmed, "* ") || strings.HasPrefix(trimmed, "+ ") {
		return true
	}
	if len(trimmed) > 2 && trimmed[0] >= '0' && trimmed[0] <= '9' {
		for i := 1; i < len(trimmed); i++ {
			if trimmed[i] == '.' || trimmed[i] == ')' {
				return i+1 < len(trimmed) && trimmed[i+1] == ' '
			}
			if trimmed[i] < '0' || trimmed[i] > '9' {
				break
			}
		}
	}
	return false
}

func allListLines(lines []string) bool {
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if !isListLine(trimmed) {
			return false
		}
	}
	return true
}
