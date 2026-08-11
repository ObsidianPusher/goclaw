package store

import (
	"encoding/json"
	"testing"
)

func TestStripProviderWireSettings(t *testing.T) {
	tests := []struct {
		name     string
		settings json.RawMessage
		want     string
	}{
		{"empty", nil, ""},
		{"wire only", json.RawMessage(`{"wire_api":"chat_completions"}`), ""},
		{"wire with extra fields", json.RawMessage(`{"wire_api":"responses","api_base":"https://api.openai.com/v1"}`), `{"api_base":"https://api.openai.com/v1"}`},
		{"unknown", json.RawMessage(`{"wire_api":"weird","name":"test"}`), `{"name":"test"}`},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := StripProviderWireSettings(tc.settings)
			if tc.want == "" {
				if got != nil {
					t.Fatalf("StripProviderWireSettings() = %s, want nil", got)
				}
				return
			}
			if string(got) != tc.want {
				t.Fatalf("StripProviderWireSettings() = %s, want %s", got, tc.want)
			}
		})
	}
}
