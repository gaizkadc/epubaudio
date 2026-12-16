package pronunciation

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func mustParse(t *testing.T, content string) *Dictionary {
	t.Helper()
	d, err := Parse(content)
	if err != nil {
		t.Fatalf("Parse(%q) error = %v", content, err)
	}
	return d
}

func TestApplyWholeWordOnly(t *testing.T) {
	d := mustParse(t, "Gaizka = gaisca\n")
	tests := []struct{ in, want string }{
		{"Gaizka llegó.", "gaisca llegó."},
		{"¿Gaizka? ¡Gaizka!", "¿gaisca? ¡gaisca!"},
		{"Gaizkari no se toca", "Gaizkari no se toca"}, // inside a larger word
		{"preGaizka tampoco", "preGaizka tampoco"},
		{"GAIZKA en mayúsculas", "gaisca en mayúsculas"}, // case-insensitive
		{"sin menciones", "sin menciones"},
		{"", ""},
	}
	for _, tt := range tests {
		if got := d.Apply(tt.in); got != tt.want {
			t.Errorf("Apply(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestApplyMultiWordWinsOverSingle(t *testing.T) {
	d := mustParse(t, "Ojeda = ojeda\nMónica Ojeda = mónica ojeda\n")
	if got, want := d.Apply("Mónica Ojeda escribió y Ojeda firmó"), "mónica ojeda escribió y ojeda firmó"; got != want {
		t.Errorf("Apply = %q, want %q", got, want)
	}
	// Whitespace inside the expression may vary in the text.
	if got, want := d.Apply("Mónica\n  Ojeda"), "mónica ojeda"; got != want {
		t.Errorf("Apply with newline = %q, want %q", got, want)
	}
}

func TestApplyDoesNotRescanReplacement(t *testing.T) {
	d := mustParse(t, "a = b\nb = c\n")
	if got, want := d.Apply("a b"), "b c"; got != want {
		t.Errorf("Apply = %q, want %q", got, want)
	}
}

func TestParseCommentsAndBlankLines(t *testing.T) {
	d := mustParse(t, "# nombres del libro\n\nGaizka = gaisca\n  \n# otro\nOjeda=ojeda\n")
	if d.Len() != 2 {
		t.Fatalf("Len = %d, want 2", d.Len())
	}
	if got, want := d.Apply("Gaizka y Ojeda"), "gaisca y ojeda"; got != want {
		t.Errorf("Apply = %q, want %q", got, want)
	}
}

func TestParseInvalidLines(t *testing.T) {
	for _, content := range []string{
		"Gaizka gaisca\n", // no '='
		"= gaisca\n",      // empty original
		"Gaizka =\n",      // empty replacement
		"# ok\nGaizka\n",  // error reports the right line
	} {
		_, err := Parse(content)
		if err == nil {
			t.Errorf("Parse(%q) expected error, got nil", content)
		}
	}
	_, err := Parse("# ok\n\nGaizka\n")
	if err == nil || !strings.Contains(err.Error(), "line 3") {
		t.Errorf("Parse error = %v, want it to mention line 3", err)
	}
}

func TestParseDuplicateLastWins(t *testing.T) {
	d := mustParse(t, "Gaizka = gaiska\nGaizka = gaisca\n")
	if d.Len() != 1 {
		t.Fatalf("Len = %d, want 1", d.Len())
	}
	if got, want := d.Apply("Gaizka"), "gaisca"; got != want {
		t.Errorf("Apply = %q, want %q", got, want)
	}
}

func TestEmptyDictionary(t *testing.T) {
	d := mustParse(t, "# solo comentarios\n\n")
	if d.Len() != 0 || d.Hash() != "" {
		t.Errorf("empty dictionary: Len = %d, Hash = %q, want 0 and \"\"", d.Len(), d.Hash())
	}
	if got := d.Apply("Gaizka"); got != "Gaizka" {
		t.Errorf("Apply = %q, want unchanged", got)
	}
	var nilDict *Dictionary
	if nilDict.Apply("Gaizka") != "Gaizka" || nilDict.Hash() != "" || nilDict.Len() != 0 {
		t.Error("nil dictionary should behave as empty")
	}
}

func TestHashChangesWithContent(t *testing.T) {
	a := mustParse(t, "Gaizka = gaisca\nOjeda = ojeda\n")
	same := mustParse(t, "# comentario\nOjeda = ojeda\n\nGaizka = gaisca\n")
	changed := mustParse(t, "Gaizka = gaiska\nOjeda = ojeda\n")
	if a.Hash() == "" {
		t.Fatal("Hash should not be empty for a non-empty dictionary")
	}
	if a.Hash() != same.Hash() {
		t.Error("Hash should ignore order, comments and blank lines")
	}
	if a.Hash() == changed.Hash() {
		t.Error("Hash should change when a correction changes")
	}
}

func TestLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pronunciations.txt")
	if err := os.WriteFile(path, []byte("Gaizka = gaisca\n"), 0644); err != nil {
		t.Fatal(err)
	}
	d, err := Load(path)
	if err != nil {
		t.Fatalf("Load error = %v", err)
	}
	if got, want := d.Apply("Gaizka"), "gaisca"; got != want {
		t.Errorf("Apply = %q, want %q", got, want)
	}

	if _, err := Load(filepath.Join(t.TempDir(), "nope.txt")); err == nil {
		t.Error("Load of missing file should error")
	}
}
