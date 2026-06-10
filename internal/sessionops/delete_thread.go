package sessionops

import (
	"context"

	"github.com/nextlevelbuilder/goclaw/internal/providers"
	"github.com/nextlevelbuilder/goclaw/internal/store"
)

func deleteThreadByTranscriptIndex(msgs []providers.Message, startIndex int) ([]providers.Message, bool) {
	if startIndex < 0 || startIndex >= len(msgs) {
		return msgs, false
	}
	if msgs[startIndex].Role != "user" {
		return msgs, false
	}

	end := len(msgs)
	for i := startIndex + 1; i < len(msgs); i++ {
		if msgs[i].Role == "user" {
			end = i
			break
		}
	}
	return append(append([]providers.Message(nil), msgs[:startIndex]...), msgs[end:]...), true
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
	nextTranscript, ok := deleteThreadByTranscriptIndex(transcript, transcriptIndex)
	if !ok {
		return false
	}

	contextMessages := session.ContextMessages
	if len(contextMessages) == 0 {
		contextMessages = session.Messages
	}
	nextContext, _ := deleteThreadByTranscriptIndex(contextMessages, transcriptIndex)

	sessions.SetSummary(ctx, sessionKey, "")
	sessions.SetHistory(ctx, sessionKey, nextContext)
	if transcriptStore, ok := any(sessions).(store.TranscriptStore); ok {
		transcriptStore.SetTranscript(ctx, sessionKey, nextTranscript)
	} else {
		sessions.SetHistory(ctx, sessionKey, nextTranscript)
	}
	_ = sessions.Save(ctx, sessionKey)
	return true
}
