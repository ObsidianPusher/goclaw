package consolidation

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/nextlevelbuilder/goclaw/internal/bgalert"
	"github.com/nextlevelbuilder/goclaw/internal/eventbus"
	"github.com/nextlevelbuilder/goclaw/internal/knowledgegraph"
	"github.com/nextlevelbuilder/goclaw/internal/store"
)

// semanticWorker handles episodic.created events → extracts KG facts from summaries.
type semanticWorker struct {
	autoIngest *knowledgegraph.UnifiedKGIngest
	eventBus   eventbus.DomainEventBus
	alertDeps  bgalert.AlertDeps
}

// Handle extracts entities and relations from an episodic summary.
func (w *semanticWorker) Handle(ctx context.Context, event eventbus.DomainEvent) error {
	payload, ok := event.Payload.(*eventbus.EpisodicCreatedPayload)
	if !ok {
		return fmt.Errorf("semantic: unexpected payload type %T", event.Payload)
	}

	// Inject tenant context so bgalert scopes correctly.
	if event.TenantID != "" {
		if tid, err := uuid.Parse(event.TenantID); err == nil {
			ctx = store.WithTenantID(ctx, tid)
		}
	}

	if payload.Summary == "" {
		return nil
	}

	if w.autoIngest == nil || !w.autoIngest.Enabled() {
		return nil
	}

	entities, relations, merged, flagged, err := w.autoIngest.Run(ctx, knowledgegraph.UnifiedKGIngestRequest{
		AgentID:     event.AgentID,
		UserID:      event.UserID,
		SourceType:  "episodic",
		SourceID:    payload.EpisodicID,
		Text:        payload.Summary,
		CreatedFrom: "episodic",
		SessionKey:  payload.SessionKey,
	})
	if err != nil {
		bgalert.ReportProviderError(ctx, w.alertDeps, "kg_extraction", err)
		return nil
	}
	if entities > 0 || relations > 0 || merged > 0 || flagged > 0 {
		// Keep this worker intentionally thin; unified ingest already owns
		// extraction, entity resolution and persistence.
	}
	return nil
}
