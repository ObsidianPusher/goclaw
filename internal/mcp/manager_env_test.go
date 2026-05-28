package mcp

import (
	"testing"
)

func TestResolveEnvVars(t *testing.T) {
	tests := []struct {
		name    string
		input   map[string]string
		wantErr bool
	}{
		{
			name:    "rejects env prefix",
			input:   map[string]string{"X-User": "env:USER", "X-Custom": "literal"},
			wantErr: true,
		},
		{
			name:    "rejects HOME env var",
			input:   map[string]string{"X-Home": "env:HOME"},
			wantErr: true,
		},
		{
			name:    "nil map",
			input:   nil,
			wantErr: false,
		},
		{
			name:    "rejects non-allowlisted env var",
			input:   map[string]string{"Authorization": "env:AWS_SECRET_KEY"},
			wantErr: true,
		},
		{
			name:    "rejects sensitive env var",
			input:   map[string]string{"X-Token": "env:DATABASE_PASSWORD"},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := resolveEnvVars(tt.input)
			if tt.wantErr {
				if err == nil {
					t.Error("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Errorf("unexpected error: %v", err)
				return
			}
			if len(got) != len(tt.input) {
				t.Fatalf("got %d keys, want %d", len(got), len(tt.input))
			}
			for k, v := range tt.input {
				if got[k] != v {
					t.Errorf("key %q: got %q, want %q", k, got[k], v)
				}
			}
		})
	}
}
