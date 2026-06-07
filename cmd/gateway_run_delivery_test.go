package cmd

import (
	"context"
	"testing"
	"time"

	"github.com/nextlevelbuilder/goclaw/internal/bus"
)

func TestPublishRunTerminalOnce_DeduplicatesByRunAndKind(t *testing.T) {
	mb := bus.New()
	defer mb.Close()

	guard := bus.NewDedupeCache(time.Minute, 16)
	msg := bus.OutboundMessage{Channel: "telegram", ChatID: "c1", Content: "hello"}

	if !publishRunTerminalOnce(mb, guard, "run-1", "reply", msg) {
		t.Fatal("first publish should succeed")
	}
	if publishRunTerminalOnce(mb, guard, "run-1", "reply", msg) {
		t.Fatal("duplicate publish should be suppressed")
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	got, ok := mb.SubscribeOutbound(ctx)
	if !ok {
		t.Fatal("expected one outbound message")
	}
	if got.Content != "hello" {
		t.Fatalf("content = %q, want hello", got.Content)
	}

	ctx2, cancel2 := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel2()
	if _, ok := mb.SubscribeOutbound(ctx2); ok {
		t.Fatal("expected no second outbound message")
	}
}

func TestPublishRunTerminalOnce_AllowsDifferentKinds(t *testing.T) {
	mb := bus.New()
	defer mb.Close()

	guard := bus.NewDedupeCache(time.Minute, 16)
	msg := bus.OutboundMessage{Channel: "telegram", ChatID: "c1", Content: ""}

	if !publishRunTerminalOnce(mb, guard, "run-2", "blocked", msg) {
		t.Fatal("blocked publish should succeed")
	}
	if !publishRunTerminalOnce(mb, guard, "run-2", "reply", msg) {
		t.Fatal("reply publish with different kind should succeed")
	}
}
