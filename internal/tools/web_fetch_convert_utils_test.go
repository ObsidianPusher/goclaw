package tools

import "testing"

func TestMarkdownToText(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "strips common markdown",
			in:   "# Title\n\nA **bold** [link](https://example.com) with `code`.",
			want: "Title\n\nA bold link with code.",
		},
		{
			name: "preserves image alt text",
			in:   "Preview: ![diagram](https://example.com/a.png)",
			want: "Preview: diagram",
		},
		{
			name: "collapses excess blank lines",
			in:   "a\n\n\n\nb",
			want: "a\n\nb",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := markdownToText(tt.in); got != tt.want {
				t.Fatalf("markdownToText(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestStripTagsFallback(t *testing.T) {
	got := stripTagsFallback("<p>Hello <strong>world</strong></p>")
	if got != "Hello world" {
		t.Fatalf("stripTagsFallback() = %q, want %q", got, "Hello world")
	}
}

func TestCleanTextOutput(t *testing.T) {
	input := "line 1   \nline 2\t\t\n\n\nline 3   "
	want := "line 1\nline 2\n\nline 3"

	if got := cleanTextOutput(input); got != want {
		t.Fatalf("cleanTextOutput() = %q, want %q", got, want)
	}
}
