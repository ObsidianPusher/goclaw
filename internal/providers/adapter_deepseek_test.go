package providers

import "testing"

func TestDeepSeekAdapterFromStreamChunk_ReasoningAlias(t *testing.T) {
	adapter, err := NewDeepSeekAdapter(ProviderConfig{APIKey: "test"})
	if err != nil {
		t.Fatalf("NewDeepSeekAdapter: %v", err)
	}

	chunk, err := adapter.FromStreamChunk([]byte(`{"choices":[{"delta":{"reasoning":"gateway reasoning"}}]}`))
	if err != nil {
		t.Fatalf("FromStreamChunk: %v", err)
	}
	if chunk == nil || chunk.Thinking != "gateway reasoning" {
		t.Fatalf("Thinking = %#v, want reasoning alias", chunk)
	}
}
