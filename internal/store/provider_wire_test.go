package store

import (
	"encoding/json"
	"testing"
)

func TestParseProviderWireSettings(t *testing.T) {
	tests := []struct {
		name     string
		settings json.RawMessage
		wantNil  bool
		wantWire string
	}{
		{"empty", nil, true, ""},
		{"chat default", json.RawMessage(`{"wire_api":"chat_completions"}`), true, ""},
		{"responses", json.RawMessage(`{"wire_api":"responses"}`), false, ProviderWireAPIResponses},
		{"unknown", json.RawMessage(`{"wire_api":"weird"}`), true, ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := ParseProviderWireSettings(tc.settings)
			if tc.wantNil {
				if got != nil {
					t.Fatalf("ParseProviderWireSettings() = %#v, want nil", got)
				}
				return
			}
			if got == nil {
				t.Fatal("ParseProviderWireSettings() = nil, want settings")
			}
			if got.WireAPI != tc.wantWire {
				t.Fatalf("WireAPI = %q, want %q", got.WireAPI, tc.wantWire)
			}
		})
	}
}
