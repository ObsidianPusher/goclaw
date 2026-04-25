//go:build sqlite || sqliteonly

package sqlitestore

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/nextlevelbuilder/goclaw/internal/store"
)

func TestSQLiteSnapshotStore_GetTimeSeries_ScansBucketTime(t *testing.T) {
	db, err := OpenDB(filepath.Join(t.TempDir(), "usage.db"))
	if err != nil {
		t.Fatalf("OpenDB: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	if err := EnsureSchema(db); err != nil {
		t.Fatalf("EnsureSchema: %v", err)
	}

	tenantID := store.MasterTenantID
	bucketHour := time.Date(2026, 4, 25, 13, 0, 0, 0, time.UTC)

	insert := func(provider, model string, requestCount, llmCalls, toolCalls, errorCount, uniqueUsers int, inputTokens, outputTokens int64, totalCost float64) {
		t.Helper()
		if _, err := db.Exec(
			`INSERT INTO usage_snapshots (
			bucket_hour, agent_id, provider, model, channel,
			input_tokens, output_tokens, cache_read_tokens, cache_create_tokens, thinking_tokens,
			total_cost, request_count, llm_call_count, tool_call_count,
			error_count, unique_users, avg_duration_ms,
			memory_docs, memory_chunks, kg_entities, kg_relations,
			tenant_id
		) VALUES (?, ?, ?, ?, '',
			?, ?, 0, 0, 0,
			?, ?, ?, ?,
			?, ?, 45,
			4, 5, 6, 7,
			?)`,
			bucketHour, nil, provider, model,
			inputTokens, outputTokens, totalCost, requestCount, llmCalls, toolCalls,
			errorCount, uniqueUsers, tenantID,
		); err != nil {
			t.Fatalf("insert snapshot: %v", err)
		}
	}

	// Provider/model row contributes LLM token + cost metrics.
	insert("openai", "gpt-4o", 0, 2, 0, 0, 0, 120, 80, 1.25)
	// Totals row contributes request + error + user metrics.
	insert("", "", 3, 0, 1, 1, 2, 0, 0, 0)

	ctx := store.WithTenantID(context.Background(), tenantID)
	rows, err := NewSQLiteSnapshotStore(db).GetTimeSeries(ctx, store.SnapshotQuery{
		From:    bucketHour.Add(-time.Hour),
		To:      bucketHour.Add(time.Hour),
		GroupBy: "hour",
	})
	if err != nil {
		t.Fatalf("GetTimeSeries: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("len(rows) = %d, want 1", len(rows))
	}
	got := rows[0]
	if !got.BucketTime.Equal(bucketHour) {
		t.Fatalf("BucketTime = %s, want %s", got.BucketTime.UTC().Format(time.RFC3339), bucketHour.Format(time.RFC3339))
	}
	if got.RequestCount != 3 || got.InputTokens != 120 || got.OutputTokens != 80 || got.TotalCost != 1.25 || got.LLMCallCount != 2 || got.ToolCallCount != 1 || got.ErrorCount != 1 || got.UniqueUsers != 2 {
		t.Fatalf("unexpected row: %+v", got)
	}
}

func TestSQLiteSnapshotStore_GetBreakdown_ReturnsRows(t *testing.T) {
	db, err := OpenDB(filepath.Join(t.TempDir(), "usage-breakdown.db"))
	if err != nil {
		t.Fatalf("OpenDB: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	if err := EnsureSchema(db); err != nil {
		t.Fatalf("EnsureSchema: %v", err)
	}

	tenantID := store.MasterTenantID
	bucketHour := time.Date(2026, 4, 25, 13, 0, 0, 0, time.UTC)
	agentID := uuid.New()
	if _, err := db.Exec(
		`INSERT INTO usage_snapshots (
			bucket_hour, agent_id, provider, model, channel,
			input_tokens, output_tokens, cache_read_tokens, cache_create_tokens, thinking_tokens,
			total_cost, request_count, llm_call_count, tool_call_count,
			error_count, unique_users, avg_duration_ms,
			memory_docs, memory_chunks, kg_entities, kg_relations,
			tenant_id
		) VALUES (?, ?, 'openai', 'gpt-4o', 'chat',
			120, 80, 0, 0, 0,
			1.25, 3, 2, 1,
			1, 2, 45,
			4, 5, 6, 7,
			?)`,
		bucketHour, agentID.String(), tenantID,
	); err != nil {
		t.Fatalf("insert snapshot: %v", err)
	}

	rows, err := NewSQLiteSnapshotStore(db).GetBreakdown(store.WithTenantID(context.Background(), tenantID), store.SnapshotQuery{
		From:    bucketHour.Add(-time.Hour),
		To:      bucketHour.Add(time.Hour),
		GroupBy: "provider",
	})
	if err != nil {
		t.Fatalf("GetBreakdown: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("len(rows) = %d, want 1", len(rows))
	}
	if rows[0].Key != "openai" {
		t.Fatalf("Key = %q, want %q", rows[0].Key, "openai")
	}
}
