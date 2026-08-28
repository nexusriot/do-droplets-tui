package spaces

import "testing"

func TestGuessContentType(t *testing.T) {
	cases := map[string]string{
		"a.json":  "application/json",
		"a.jsonl": "application/jsonl",
		"a.md":    "text/markdown",
		"a.deb":   "application/vnd.debian.binary-package",
		"a.iso":   "application/x-iso9660-image",
		// Anything unrecognised still declares something, so an upload never
		// goes out with no Content-Type.
		"a.unknown-suffix": "application/octet-stream",
		"noextension":      "application/octet-stream",
	}
	for path, want := range cases {
		if got := GuessContentType(path); got != want {
			t.Errorf("GuessContentType(%q) = %q, want %q", path, got, want)
		}
	}
	// Case in the extension must not matter.
	if got := GuessContentType("A.JSON"); got != "application/json" {
		t.Errorf("uppercase extension = %q", got)
	}
}

func TestNewRequiresAccessKey(t *testing.T) {
	if _, err := New("  ", "secret", "fra1"); err == nil {
		t.Fatal("an empty access key must be reported at construction")
	}
	c, err := New("ak", "sk", "")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if c.region != "fra1" {
		t.Errorf("region = %q, want the fra1 default", c.region)
	}
}
