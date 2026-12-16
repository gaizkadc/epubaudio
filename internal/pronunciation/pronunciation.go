// Package pronunciation implements a plain-text pronunciation dictionary:
// one correction per line in the form "original = how it should sound".
//
// The respelling is orthographic on purpose (e.g. "Gaizka = gaisca"): every
// TTS engine epubaudio supports can read it, unlike IPA phonetics.
package pronunciation

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"sort"
	"strings"
	"unicode"
)

type entry struct {
	original    string
	replacement string
	// runes is the original, lower-cased, used for matching.
	runes []rune
}

// Dictionary is a parsed pronunciation dictionary. The zero value and a nil
// *Dictionary both behave as an empty dictionary.
type Dictionary struct {
	entries []entry // sorted longest-original-first
	hash    string
}

// Load reads and parses the dictionary file at path.
//
// Format: one correction per line, "original = how it sounds". Blank lines
// and lines starting with '#' are ignored. If an original appears more than
// once (case-insensitively), the last line wins.
func Load(path string) (*Dictionary, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("pronunciation dictionary: %w", err)
	}
	d, err := Parse(string(data))
	if err != nil {
		return nil, fmt.Errorf("pronunciation dictionary %s: %w", path, err)
	}
	return d, nil
}

// Parse parses dictionary contents in the format described for Load.
func Parse(content string) (*Dictionary, error) {
	byKey := make(map[string]entry)
	for i, raw := range strings.Split(content, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		original, replacement, found := strings.Cut(line, "=")
		original = strings.TrimSpace(original)
		replacement = strings.TrimSpace(replacement)
		if !found || original == "" || replacement == "" {
			return nil, fmt.Errorf("line %d: expected 'original = how it sounds', got %q", i+1, line)
		}
		byKey[strings.ToLower(original)] = entry{
			original:    original,
			replacement: replacement,
			runes:       []rune(strings.ToLower(original)),
		}
	}

	d := &Dictionary{}
	for _, e := range byKey {
		d.entries = append(d.entries, e)
	}
	// Longest original first, so multi-word expressions win over the
	// single words they contain. Ties break alphabetically for stability.
	sort.Slice(d.entries, func(i, j int) bool {
		if len(d.entries[i].runes) != len(d.entries[j].runes) {
			return len(d.entries[i].runes) > len(d.entries[j].runes)
		}
		return d.entries[i].original < d.entries[j].original
	})
	d.hash = d.computeHash()
	return d, nil
}

// Len returns the number of corrections in the dictionary.
func (d *Dictionary) Len() int {
	if d == nil {
		return 0
	}
	return len(d.entries)
}

// Hash identifies the dictionary contents. It is empty for an empty
// dictionary, and changes whenever any correction changes, so callers can
// include it in cache keys: reconverting with a fixed pronunciation must
// not serve audio synthesized with the old one.
func (d *Dictionary) Hash() string {
	if d == nil {
		return ""
	}
	return d.hash
}

func (d *Dictionary) computeHash() string {
	if len(d.entries) == 0 {
		return ""
	}
	// Canonical form: sorted by original, independent of file order,
	// comments and blank lines.
	canonical := make([]entry, len(d.entries))
	copy(canonical, d.entries)
	sort.Slice(canonical, func(i, j int) bool {
		return strings.ToLower(canonical[i].original) < strings.ToLower(canonical[j].original)
	})
	h := sha256.New()
	for _, e := range canonical {
		fmt.Fprintf(h, "%s\x00%s\n", strings.ToLower(e.original), e.replacement)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// Apply returns text with every dictionary correction applied.
//
// Matching is case-insensitive and whole-word only: an original never
// matches inside a larger word. When several originals could match at the
// same position, the longest wins, so multi-word expressions beat the
// single words they contain. Whitespace inside a multi-word original
// matches any run of whitespace in the text. Replacements are written
// exactly as given in the dictionary and are not re-scanned.
func (d *Dictionary) Apply(text string) string {
	if d == nil || len(d.entries) == 0 || text == "" {
		return text
	}
	runes := []rune(text)
	var b strings.Builder
	b.Grow(len(text))

	for i := 0; i < len(runes); {
		if i > 0 && isWordRune(runes[i-1]) {
			b.WriteRune(runes[i])
			i++
			continue
		}
		matched := false
		for _, e := range d.entries {
			if n, ok := matchAt(runes, i, e.runes); ok {
				b.WriteString(e.replacement)
				i += n
				matched = true
				break
			}
		}
		if !matched {
			b.WriteRune(runes[i])
			i++
		}
	}
	return b.String()
}

// matchAt reports whether original (lower-cased runes) matches text starting
// at pos, ending on a word boundary. It returns the number of text runes
// consumed.
func matchAt(text []rune, pos int, original []rune) (int, bool) {
	t := pos
	for _, want := range original {
		if unicode.IsSpace(want) {
			// A space in the original matches any run of whitespace,
			// but there must be at least one.
			if t >= len(text) || !unicode.IsSpace(text[t]) {
				return 0, false
			}
			for t < len(text) && unicode.IsSpace(text[t]) {
				t++
			}
			continue
		}
		if t >= len(text) || unicode.ToLower(text[t]) != want {
			return 0, false
		}
		t++
	}
	if t < len(text) && isWordRune(text[t]) {
		return 0, false
	}
	return t - pos, true
}

func isWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_'
}
