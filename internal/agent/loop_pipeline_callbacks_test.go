package agent

import (
	"context"
	"testing"

	"github.com/nextlevelbuilder/goclaw/internal/pipeline"
	"github.com/nextlevelbuilder/goclaw/internal/providers"
	"github.com/nextlevelbuilder/goclaw/internal/store"
)

type captureSessionStore struct {
	nopSessionStore
	added []providers.Message
}

func (s *captureSessionStore) AddMessage(_ context.Context, _ string, msg providers.Message) {
	s.added = append(s.added, msg)
}

func TestFlushMessagesPersistsEnrichedCurrentUserMessage(t *testing.T) {
	sessionStore := &captureSessionStore{}
	loop := &Loop{sessions: sessionStore}
	req := &RunRequest{
		Message:    "原始文本",
		SessionKey: "session-1",
	}

	var currentTurnUserMessage *providers.Message
	enrichMedia := loop.makeEnrichMedia(req, &currentTurnUserMessage)
	flushMessages := loop.makeFlushMessages(req, &currentTurnUserMessage)

	state := pipeline.NewRunState(&pipeline.RunInput{SessionKey: req.SessionKey}, nil, "", nil)
	state.Messages.SetHistory([]providers.Message{
		{Role: "system", Content: "sys"},
		{
			Role:    "user",
			Content: `<media:image id="img-1" path="/tmp/img.png">`,
			MediaRefs: []providers.MediaRef{{
				ID:       "img-1",
				Kind:     "image",
				Path:     "/tmp/img.png",
				MimeType: "image/png",
			}},
		},
	})

	if err := enrichMedia(context.Background(), state); err != nil {
		t.Fatalf("enrichMedia() error = %v", err)
	}
	if currentTurnUserMessage == nil {
		t.Fatal("currentTurnUserMessage = nil, want captured user message")
	}

	if err := flushMessages(context.Background(), req.SessionKey, nil); err != nil {
		t.Fatalf("flushMessages() error = %v", err)
	}
	if len(sessionStore.added) != 1 {
		t.Fatalf("AddMessage calls = %d, want 1", len(sessionStore.added))
	}

	got := sessionStore.added[0]
	if got.Content != `<media:image id="img-1" path="/tmp/img.png">` {
		t.Fatalf("persisted user content = %q, want enriched content", got.Content)
	}
	if len(got.MediaRefs) != 1 || got.MediaRefs[0].ID != "img-1" {
		t.Fatalf("persisted user mediaRefs = %#v, want enriched media refs", got.MediaRefs)
	}
}

var _ store.SessionStore = (*captureSessionStore)(nil)
