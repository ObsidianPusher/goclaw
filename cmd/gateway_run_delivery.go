package cmd

import (
	"fmt"
	"log/slog"

	"github.com/nextlevelbuilder/goclaw/internal/bus"
)

func publishRunTerminalOnce(msgBus *bus.MessageBus, guard *bus.DedupeCache, runID, kind string, msg bus.OutboundMessage) bool {
	if guard != nil && runID != "" {
		key := fmt.Sprintf("%s|%s|%s|%s", runID, kind, msg.Channel, msg.ChatID)
		if guard.IsDuplicate(key) {
			slog.Warn("inbound: suppressed duplicate terminal publish", "run_id", runID, "kind", kind, "channel", msg.Channel, "chat_id", msg.ChatID)
			return false
		}
	}
	msgBus.PublishOutbound(msg)
	return true
}
