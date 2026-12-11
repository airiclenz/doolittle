package task

import (
	"strings"
	"testing"

	"github.com/airiclenz/capcom/store"
)

func TestGenerateID_Titles(t *testing.T) {
	t.Parallel()
	longWord := strings.Repeat("a", 60)
	tests := []struct {
		name  string
		title string
		want  string
	}{
		{name: "first three words", title: "Buy milk and eggs", want: "buy-milk-and"},
		{name: "fewer than three words", title: "Call mum", want: "call-mum"},
		{name: "punctuation dropped", title: "Don't forget: the keys!", want: "dont-forget-the"},
		{name: "non-ASCII letters dropped", title: "Café crème brûlée", want: "caf-crme-brle"},
		{name: "non-ASCII-only words skipped", title: "日本 — renew passport now", want: "renew-passport-now"},
		{name: "digits kept", title: "Pay 2026 taxes", want: "pay-2026-taxes"},
		{name: "a 60-character word cut to the limit", title: longWord, want: longWord[:maxIDLength]},
		{name: "cut leaves no trailing hyphen", title: strings.Repeat("b", 39) + " c", want: strings.Repeat("b", 39)},
		{name: "no usable word", title: "!!!", want: fallbackIDBase},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := generateID(tt.title)

			if got != tt.want {
				t.Errorf("generateID(%q) = %q, want %q", tt.title, got, tt.want)
			}
		})
	}
}

func TestIDCandidate_Attempts(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		base    string
		attempt int
		want    string
	}{
		{name: "bare base first", base: "buy-milk-and", attempt: 0, want: "buy-milk-and"},
		{name: "second candidate takes -2", base: "buy-milk-and", attempt: 1, want: "buy-milk-and-2"},
		{name: "fallback base starts at -1", base: fallbackIDBase, attempt: 0, want: "task-1"},
		{name: "fallback base counts on", base: fallbackIDBase, attempt: 1, want: "task-2"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := idCandidate(tt.base, tt.attempt)

			if got != tt.want {
				t.Errorf("idCandidate(%q, %d) = %q, want %q", tt.base, tt.attempt, got, tt.want)
			}
		})
	}
}

func TestIDCandidate_LongBaseWithSuffix100_StaysValid(t *testing.T) {
	t.Parallel()
	base := strings.Repeat("a", 18) + "-" + strings.Repeat("b", 18)

	got := idCandidate(base, 99)

	if !strings.HasSuffix(got, "-100") || len(got) > maxIDLength {
		t.Errorf("idCandidate = %q (%d characters), want a -100 suffix within %d", got, len(got), maxIDLength)
	}
	if err := store.ValidID(got); err != nil {
		t.Errorf("ValidID(%q) = %v", got, err)
	}
}
