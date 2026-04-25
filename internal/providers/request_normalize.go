package providers

import (
	"fmt"
	"log/slog"
)

const normalizedMissingToolResult = "[Tool result missing during request normalization]"

// normalizeMessagesForRequest repairs malformed tool-call transcripts before
// provider-specific wire serialization. This is a final safety net: request
// builders should never emit orphan tool results or dangling tool calls.
func normalizeMessagesForRequest(msgs []Message) []Message {
	if len(msgs) == 0 {
		return nil
	}

	out := make([]Message, 0, len(msgs))
	nextSyntheticID := 0

	for i := 0; i < len(msgs); i++ {
		msg := msgs[i]

		if msg.Role == "tool" {
			slog.Warn("providers: dropping orphan tool result before serialization",
				"tool_call_id", msg.ToolCallID)
			continue
		}

		if msg.Role == "assistant" && len(msg.ToolCalls) > 0 {
			normalized := msg
			normalized.ToolCalls = make([]ToolCall, 0, len(msg.ToolCalls))
			idQueue := make(map[string][]string, len(msg.ToolCalls))
			expected := make(map[string]ToolCall, len(msg.ToolCalls))
			rewritten := false

			seenInTurn := make(map[string]int, len(msg.ToolCalls))
			for idx, tc := range msg.ToolCalls {
				origID := tc.ID
				if origID == "" {
					nextSyntheticID++
					origID = fmt.Sprintf("normalized_tool_call_%d", nextSyntheticID)
					rewritten = true
				}
				newID := origID
				if seenInTurn[origID] > 0 {
					newID = fmt.Sprintf("%s_dedup_%d", origID, seenInTurn[origID])
					rewritten = true
				}
				seenInTurn[origID]++
				tc.ID = newID
				normalized.ToolCalls = append(normalized.ToolCalls, tc)
				idQueue[origID] = append(idQueue[origID], newID)
				expected[newID] = tc
				_ = idx
			}
			if rewritten {
				normalized.RawAssistantContent = nil
			}
			out = append(out, normalized)

			for i+1 < len(msgs) && msgs[i+1].Role == "tool" {
				i++
				toolMsg := msgs[i]
				origID := toolMsg.ToolCallID
				queue := idQueue[origID]
				if len(queue) == 0 {
					slog.Warn("providers: dropping mismatched tool result before serialization",
						"tool_call_id", toolMsg.ToolCallID)
					continue
				}
				toolMsg.ToolCallID = queue[0]
				idQueue[origID] = queue[1:]
				delete(expected, toolMsg.ToolCallID)
				out = append(out, toolMsg)
			}

			for _, tc := range normalized.ToolCalls {
				if _, ok := expected[tc.ID]; !ok {
					continue
				}
				out = append(out, Message{
					Role:       "tool",
					ToolCallID: tc.ID,
					Content:    normalizedMissingToolResult,
					IsError:    true,
				})
			}
			continue
		}

		out = append(out, msg)
	}

	return out
}
