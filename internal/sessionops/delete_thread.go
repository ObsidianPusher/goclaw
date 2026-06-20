package sessionops

import (
	"context"

	"github.com/nextlevelbuilder/goclaw/internal/providers"
	"github.com/nextlevelbuilder/goclaw/internal/store"
)

func deleteThreadByTranscriptIndex(msgs []providers.Message, startIndex int) ([]providers.Message, []providers.Message, bool) {
	if startIndex < 0 || startIndex >= len(msgs) {
		return msgs, nil, false
	}
	if msgs[startIndex].Role != "user" {
		return msgs, nil, false
	}

	end := len(msgs)
	for i := startIndex + 1; i < len(msgs); i++ {
		if msgs[i].Role == "user" {
			end = i
			break
		}
	}
	removed := append([]providers.Message(nil), msgs[startIndex:end]...)
	next := append(append([]providers.Message(nil), msgs[:startIndex]...), msgs[end:]...)
	return next, removed, true
}

func deleteMatchingThreadFromContext(contextMsgs, removedThread []providers.Message) []providers.Message {
	if len(contextMsgs) == 0 || len(removedThread) == 0 {
		return append([]providers.Message(nil), contextMsgs...)
	}
	if idx, ok := findExactThreadStart(contextMsgs, removedThread); ok {
		return append(append([]providers.Message(nil), contextMsgs[:idx]...), contextMsgs[idx+len(removedThread):]...)
	}
	if idx, ok := findUserThreadByLeadMessage(contextMsgs, removedThread[0]); ok {
		end := len(contextMsgs)
		for i := idx + 1; i < len(contextMsgs); i++ {
			if contextMsgs[i].Role == "user" {
				end = i
				break
			}
		}
		return append(append([]providers.Message(nil), contextMsgs[:idx]...), contextMsgs[end:]...)
	}
	return append([]providers.Message(nil), contextMsgs...)
}

func findExactThreadStart(contextMsgs, removedThread []providers.Message) (int, bool) {
	limit := len(contextMsgs) - len(removedThread)
	for start := 0; start <= limit; start++ {
		match := true
		for offset := range removedThread {
			if !sameThreadMessage(contextMsgs[start+offset], removedThread[offset]) {
				match = false
				break
			}
		}
		if match {
			return start, true
		}
	}
	return 0, false
}

func findUserThreadByLeadMessage(contextMsgs []providers.Message, lead providers.Message) (int, bool) {
	for i, msg := range contextMsgs {
		if msg.Role != "user" {
			continue
		}
		if sameThreadMessage(msg, lead) {
			return i, true
		}
	}
	return 0, false
}

func sameThreadMessage(left, right providers.Message) bool {
	return left.Role == right.Role && left.Content == right.Content && left.ToolCallID == right.ToolCallID
}

func DeleteSessionThread(ctx context.Context, sessions store.SessionStore, sessionKey string, transcriptIndex int) bool {
	if sessions == nil || sessionKey == "" || transcriptIndex < 0 {
		return false
	}

	session := sessions.Get(ctx, sessionKey)
	if session == nil {
		return false
	}

	transcript := store.TranscriptMessages(ctx, sessions, sessionKey)
	nextTranscript, removedThread, ok := deleteThreadByTranscriptIndex(transcript, transcriptIndex)
	if !ok {
		return false
	}
	currentContext := sessions.GetHistory(ctx, sessionKey)
	nextContext := deleteMatchingThreadFromContext(currentContext, removedThread)

	sessions.SetSummary(ctx, sessionKey, "")
	if transcriptStore, ok := any(sessions).(store.TranscriptStore); ok {
		transcriptStore.SetTranscript(ctx, sessionKey, nextTranscript)
	}
	// Preserve the pruned runtime context shape instead of restoring the full transcript.
	sessions.SetHistory(ctx, sessionKey, nextContext)
	_ = sessions.Save(ctx, sessionKey)
	return true
}
