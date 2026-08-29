package providers

import "strings"

// collapseDeepSeekToolCallsWithoutReasoning converts completed tool-call cycles
// that cannot satisfy DeepSeek's reasoning_content replay contract into ordinary
// conversation context. reasoning_content is opaque provider output, so it must
// never be invented or replaced with an empty value.
func collapseDeepSeekToolCallsWithoutReasoning(msgs []Message) []Message {
	var collapseIDs map[string]struct{}
	for _, msg := range msgs {
		if msg.Role != "assistant" || len(msg.ToolCalls) == 0 || strings.TrimSpace(msg.Thinking) != "" {
			continue
		}
		if collapseIDs == nil {
			collapseIDs = make(map[string]struct{})
		}
		for _, call := range msg.ToolCalls {
			collapseIDs[call.ID] = struct{}{}
		}
	}
	if len(collapseIDs) == 0 {
		return msgs
	}

	result := make([]Message, 0, len(msgs))
	for i := 0; i < len(msgs); i++ {
		msg := msgs[i]
		if msg.Role == "assistant" && len(msg.ToolCalls) > 0 {
			if _, collapse := collapseIDs[msg.ToolCalls[0].ID]; collapse {
				if msg.Content != "" {
					result = append(result, Message{Role: "assistant", Content: msg.Content})
				}

				var results []string
				for i+1 < len(msgs) && msgs[i+1].Role == "tool" {
					next := msgs[i+1]
					if _, collapse := collapseIDs[next.ToolCallID]; !collapse {
						break
					}
					i++
					if content := strings.TrimSpace(next.Content); content != "" {
						results = append(results, content)
					}
				}
				if len(results) > 0 {
					result = append(result, Message{Role: "user", Content: strings.Join(results, "\n\n")})
				}
				continue
			}
		}

		if msg.Role == "tool" {
			if _, collapse := collapseIDs[msg.ToolCallID]; collapse {
				continue
			}
		}
		result = append(result, msg)
	}
	return mergeAdjacentDeepSeekUserMessages(result)
}

// mergeAdjacentDeepSeekUserMessages keeps fallback context valid for APIs that
// require alternating conversation roles. It only runs after an unsupported
// tool cycle has been reduced to ordinary user context.
func mergeAdjacentDeepSeekUserMessages(msgs []Message) []Message {
	result := make([]Message, 0, len(msgs))
	for _, msg := range msgs {
		if msg.Role == "user" && len(result) > 0 && result[len(result)-1].Role == "user" {
			previous := &result[len(result)-1]
			if previous.Content == "" {
				previous.Content = msg.Content
			} else if msg.Content != "" {
				previous.Content += "\n\n" + msg.Content
			}
			continue
		}
		result = append(result, msg)
	}
	return result
}
