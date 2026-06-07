package i18n

import "testing"

func TestT_ValidLocaleAndKey(t *testing.T) {
	tests := []struct {
		name    string
		locale  string
		key     string
		args    []any
		wantMsg string
		wantKey bool
	}{
		{
			name:    "English - simple message without args",
			locale:  LocaleEN,
			key:     MsgRequired,
			wantMsg: "%s is required",
		},
		{
			name:    "English - message with args",
			locale:  LocaleEN,
			key:     MsgRequired,
			args:    []any{"email"},
			wantMsg: "email is required",
		},
		{
			name:    "Chinese - has translation with args",
			locale:  LocaleZH,
			key:     MsgRequired,
			args:    []any{"username"},
			wantMsg: "username 是必填项",
		},
		{
			name:    "English - invalid key returns key itself",
			locale:  LocaleEN,
			key:     "nonexistent.key",
			wantMsg: "nonexistent.key",
			wantKey: true,
		},
		{
			name:    "Unsupported locale - fallback to English",
			locale:  "fr",
			key:     MsgRequired,
			wantMsg: "%s is required",
		},
		{
			name:    "Empty locale - falls back to English",
			locale:  "",
			key:     MsgRequired,
			wantMsg: "%s is required",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := T(tt.locale, tt.key, tt.args...)
			if tt.wantKey {
				if result != tt.key {
					t.Fatalf("T(%q, %q) = %q; want key %q", tt.locale, tt.key, result, tt.key)
				}
				return
			}
			if result != tt.wantMsg {
				t.Fatalf("T(%q, %q, %v) = %q; want %q", tt.locale, tt.key, tt.args, result, tt.wantMsg)
			}
		})
	}
}

func TestT_MultipleArgs(t *testing.T) {
	got := T(LocaleEN, MsgNotFound, "agent", "abc123")
	want := "agent not found: abc123"
	if got != want {
		t.Fatalf("T(LocaleEN, MsgNotFound, ...)= %q; want %q", got, want)
	}
}

func TestT_EmptyArgsOnTemplateString(t *testing.T) {
	if got := T(LocaleEN, MsgRequired); got != "%s is required" {
		t.Fatalf("got %q", got)
	}
}

func TestIsSupportedLocale(t *testing.T) {
	if !IsSupported(LocaleEN) || !IsSupported(LocaleZH) {
		t.Fatal("expected en/zh to be supported")
	}
	if IsSupported("vi") || IsSupported("fr") || IsSupported("") {
		t.Fatal("unexpected unsupported locale marked as supported")
	}
}

func TestNormalizeLocale(t *testing.T) {
	tests := []struct {
		locale     string
		wantNormal string
	}{
		{locale: LocaleEN, wantNormal: LocaleEN},
		{locale: LocaleZH, wantNormal: LocaleZH},
		{locale: "en-US", wantNormal: LocaleEN},
		{locale: "zh-CN", wantNormal: LocaleZH},
		{locale: "zh-TW", wantNormal: LocaleZH},
		{locale: "fr", wantNormal: DefaultLocale},
		{locale: "fr-CA", wantNormal: DefaultLocale},
		{locale: "", wantNormal: DefaultLocale},
	}
	for _, tt := range tests {
		if got := Normalize(tt.locale); got != tt.wantNormal {
			t.Fatalf("Normalize(%q) = %q; want %q", tt.locale, got, tt.wantNormal)
		}
	}
}
