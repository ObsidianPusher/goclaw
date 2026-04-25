//go:build sqlite || sqliteonly

package sqlitestore

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/nextlevelbuilder/goclaw/internal/store"
)

// buildVietnameseFixtureMessages constructs n synthetic messages with Vietnamese UTF-8
// content (~300 runes each) to exercise the multi-byte heuristic path.
// Returns messages as a []map[string]string suitable for JSON encoding if needed,
// but here we use the in-memory store API directly.
func buildVietnameseMessages(n int) []string {
	// ~300-rune Vietnamese segment (uses 3-byte UTF-8 chars for diacritics).
	segment := strings.Repeat(
		"Xin chào! Đây là nội dung kiểm tra với ký tự tiếng Việt đặc biệt: ắ ặ ầ ẩ ầ ậ ề ể ễ ệ. ",
		10,
	)
	runes := []rune(segment)
	if len(runes) > 300 {
		segment = string(runes[:300])
	}
	msgs := make([]string, n)
	for i := range msgs {
		msgs[i] = segment
	}
	return msgs
}

// TestSessionDisplayTokens_Integration_SQLite exercises the full SQLite round-trip:
// SetLastPromptTokens → Save → ListPagedRich returns the current-session heuristic,
// then evicts cache and verifies GetLastPromptTokens still restores calibration data from DB.
//
// This is an end-to-end integration test for Phase 02 (metadata persistence) using a
// Vietnamese UTF-8 fixture to match trace-019dab16 characteristics.
func TestSessionDisplayTokens_Integration_SQLite(t *testing.T) {
	db := openTestDB(t)
	if err := EnsureSchema(db); err != nil {
		t.Fatalf("EnsureSchema: %v", err)
	}

	sessionStore := NewSQLiteSessionStore(db)
	ctx := store.WithTenantID(context.Background(), store.MasterTenantID)

	const sessionKey = "agent:test-vn:direct:user-display-integration"
	const stalePromptTokens = 187000
	const wantMsgCount = 620
	const summary = "Tóm tắt cuộc hội thoại đã nén."

	// Persist a compacted session footprint but also store a stale high-watermark
	// last_prompt_tokens value to verify ListPagedRich no longer shows stale usage.
	msgs := buildVietnameseMessages(3)
	sessionJSON := `[` +
		`{"role":"user","content":"` + msgs[0] + `"},` +
		`{"role":"assistant","content":"` + msgs[1] + `"},` +
		`{"role":"user","content":"` + msgs[2] + `"}` +
		`]`
	_, err := db.Exec(`INSERT INTO sessions
		(id, session_key, messages, summary, metadata, tenant_id, created_at, updated_at)
		VALUES (?, ?, ?, ?, '{}', ?, datetime('now'), datetime('now'))`,
		uuid.New().String(), sessionKey, sessionJSON, summary, store.MasterTenantID.String())
	if err != nil {
		t.Fatalf("INSERT session: %v", err)
	}

	sessionStore.GetOrCreate(ctx, sessionKey)
	sessionStore.SetLastPromptTokens(ctx, sessionKey, stalePromptTokens, wantMsgCount)
	if err := sessionStore.Save(ctx, sessionKey); err != nil {
		t.Fatalf("Save: %v", err)
	}

	// --- Assert 1: ListPagedRich returns current session estimate, not stale prompt tokens ---
	result := sessionStore.ListPagedRich(ctx, store.SessionListOpts{Limit: 10})
	if result.Total != 1 {
		t.Fatalf("Total = %d, want 1", result.Total)
	}
	if len(result.Sessions) != 1 {
		t.Fatalf("len(Sessions) = %d, want 1", len(result.Sessions))
	}

	got := result.Sessions[0].EstimatedTokens
	if got >= stalePromptTokens {
		t.Errorf("EstimatedTokens = %d, want value well below stale metadata %d", got, stalePromptTokens)
	}
	if got <= 12000 {
		t.Errorf("EstimatedTokens = %d, want value above empty-session baseline", got)
	}

	// --- Assert 2: Cache flush + reload restores last_prompt_tokens calibration from DB ---
	sessionStore.mu.Lock()
	delete(sessionStore.cache, sessionCacheKey(ctx, sessionKey))
	sessionStore.mu.Unlock()

	// Reload from DB by calling Get.
	reloaded := sessionStore.Get(ctx, sessionKey)
	if reloaded == nil {
		t.Fatal("Get after cache eviction returned nil")
	}

	gotTokens, gotMsgCount := sessionStore.GetLastPromptTokens(ctx, sessionKey)
	if gotTokens != stalePromptTokens {
		t.Errorf("GetLastPromptTokens tokens = %d, want %d (after DB reload)", gotTokens, stalePromptTokens)
	}
	if gotMsgCount != wantMsgCount {
		t.Errorf("GetLastPromptTokens msgCount = %d, want %d (after DB reload)", gotMsgCount, wantMsgCount)
	}

	// --- Assert 3: Second ListPagedRich after reload still returns current estimate ---
	result2 := sessionStore.ListPagedRich(ctx, store.SessionListOpts{Limit: 10})
	if result2.Total != 1 {
		t.Fatalf("second Total = %d, want 1", result2.Total)
	}
	got2 := result2.Sessions[0].EstimatedTokens
	if got2 != got {
		t.Errorf("second ListPagedRich EstimatedTokens = %d, want %d after DB reload", got2, got)
	}
}
