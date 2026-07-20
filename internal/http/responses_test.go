package http

import "testing"

func TestExtractResponseMessages_FromMessages(t *testing.T) {
	req := &responsesRequest{
		Messages: []chatMessage{{Role: "user", Content: "hello"}},
	}
	msgs := extractResponseMessages(req)
	if len(msgs) != 1 || msgs[0].Content != "hello" {
		t.Fatalf("expected messages to pass through, got %#v", msgs)
	}
}

func TestExtractResponseMessages_FromStringInput(t *testing.T) {
	req := &responsesRequest{Input: "hello"}
	msgs := extractResponseMessages(req)
	if len(msgs) != 1 || msgs[0].Role != "user" || msgs[0].Content != "hello" {
		t.Fatalf("expected string input to map to a user message, got %#v", msgs)
	}
}

func TestExtractResponseMessages_FromArrayInput(t *testing.T) {
	req := &responsesRequest{
		Input: []any{
			map[string]any{
				"role": "user",
				"content": []any{
					map[string]any{"type": "input_text", "text": "hello"},
					map[string]any{"type": "text", "text": "world"},
				},
			},
		},
	}
	msgs := extractResponseMessages(req)
	if len(msgs) != 1 || msgs[0].Content != "hello\nworld" {
		t.Fatalf("expected array input to be flattened, got %#v", msgs)
	}
}

