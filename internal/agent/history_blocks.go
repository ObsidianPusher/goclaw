package agent

import (
	"fmt"
	"strings"

	"github.com/nextlevelbuilder/goclaw/internal/providers"
)

type historyBlockKind string

const (
	historyBlockSingle     historyBlockKind = "single"
	historyBlockToolChain  historyBlockKind = "tool_chain"
	historyBlockOrphanTool historyBlockKind = "orphan_tool"
)

// historyBlock is the atomic unit for history truncation/compaction.
// Tool chains must be preserved or summarized as a whole — never split.
type historyBlock struct {
	Kind           historyBlockKind
	Start          int
	End            int
	Messages       []providers.Message
	HasToolResults bool
}

func buildHistoryBlocks(msgs []providers.Message) []historyBlock {
	if len(msgs) == 0 {
		return nil
	}

	blocks := make([]historyBlock, 0, len(msgs))
	for i := 0; i < len(msgs); {
		msg := msgs[i]

		if msg.Role == "assistant" && len(msg.ToolCalls) > 0 {
			start := i
			end := i + 1
			hasToolResults := false

			for end < len(msgs) && msgs[end].Role == "tool" {
				hasToolResults = true
				end++
			}
			if hasToolResults && end < len(msgs) && msgs[end].Role == "assistant" && len(msgs[end].ToolCalls) == 0 {
				end++
			}

			blocks = append(blocks, historyBlock{
				Kind:           historyBlockToolChain,
				Start:          start,
				End:            end,
				Messages:       msgs[start:end],
				HasToolResults: hasToolResults,
			})
			i = end
			continue
		}

		if msg.Role == "tool" {
			start := i
			end := i + 1
			for end < len(msgs) && msgs[end].Role == "tool" {
				end++
			}
			blocks = append(blocks, historyBlock{
				Kind:     historyBlockOrphanTool,
				Start:    start,
				End:      end,
				Messages: msgs[start:end],
			})
			i = end
			continue
		}

		blocks = append(blocks, historyBlock{
			Kind:     historyBlockSingle,
			Start:    i,
			End:      i + 1,
			Messages: msgs[i : i+1],
		})
		i++
	}

	return blocks
}

func flattenHistoryBlocks(blocks []historyBlock) []providers.Message {
	if len(blocks) == 0 {
		return nil
	}
	total := 0
	for _, block := range blocks {
		total += len(block.Messages)
	}
	out := make([]providers.Message, 0, total)
	for _, block := range blocks {
		out = append(out, block.Messages...)
	}
	return out
}

func historySplitIndexByBlocks(msgs []providers.Message, keepMinMessages int, keepMinRatio float64) int {
	if len(msgs) == 0 {
		return 0
	}
	blocks := buildHistoryBlocks(msgs)
	if len(blocks) == 0 {
		return 0
	}

	target := keepMinMessages
	if keepByRatio := int(float64(len(msgs)) * keepMinRatio); keepByRatio > target {
		target = keepByRatio
	}
	if target <= 0 {
		target = 1
	}

	kept := 0
	splitIdx := len(msgs)
	for i := len(blocks) - 1; i >= 0; i-- {
		kept += len(blocks[i].Messages)
		splitIdx = blocks[i].Start
		if kept >= target {
			break
		}
	}
	return splitIdx
}

func renderMessagesForCompaction(msgs []providers.Message) string {
	if len(msgs) == 0 {
		return ""
	}

	var sb strings.Builder
	for _, block := range buildHistoryBlocks(msgs) {
		switch block.Kind {
		case historyBlockToolChain:
			renderToolChainBlock(&sb, block)
		default:
			for _, m := range block.Messages {
				switch m.Role {
				case "user":
					sb.WriteString(fmt.Sprintf("user: %s\n", m.Content))
				case "assistant":
					sb.WriteString(fmt.Sprintf("assistant: %s\n", SanitizeAssistantContent(m.Content)))
				case "tool":
					sb.WriteString(fmt.Sprintf("tool_result[%s]: %s\n", m.ToolCallID, m.Content))
				}
			}
		}
	}
	return sb.String()
}

func renderToolChainBlock(sb *strings.Builder, block historyBlock) {
	if len(block.Messages) == 0 {
		return
	}
	first := block.Messages[0]
	if len(first.ToolCalls) > 0 {
		for _, tc := range first.ToolCalls {
			sb.WriteString(fmt.Sprintf("assistant_tool_use[%s]: %s args=%v\n", tc.ID, tc.Name, tc.Arguments))
		}
	}
	for _, msg := range block.Messages[1:] {
		switch msg.Role {
		case "tool":
			sb.WriteString(fmt.Sprintf("tool_result[%s]: %s\n", msg.ToolCallID, msg.Content))
		case "assistant":
			sb.WriteString(fmt.Sprintf("assistant_after_tool: %s\n", SanitizeAssistantContent(msg.Content)))
		case "user":
			sb.WriteString(fmt.Sprintf("user: %s\n", msg.Content))
		}
	}
}
