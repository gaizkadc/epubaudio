package converter

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"epubaudio/internal/model"
	"epubaudio/internal/pronunciation"
	"epubaudio/internal/tts"
)

// fakeSynthesizer records the texts it is asked to synthesize and writes a
// file large enough to count as cached audio.
type fakeSynthesizer struct {
	texts []string
}

func (f *fakeSynthesizer) Name() string { return "fake" }

func (f *fakeSynthesizer) Synthesize(_ context.Context, text, outPath string, _ tts.Options) error {
	f.texts = append(f.texts, text)
	return os.WriteFile(outPath, []byte(strings.Repeat("x", 2048)), 0644)
}

func mustDict(t *testing.T, content string) *pronunciation.Dictionary {
	t.Helper()
	d, err := pronunciation.Parse(content)
	if err != nil {
		t.Fatalf("Parse error = %v", err)
	}
	return d
}

func TestCachePathsIncludeDictionaryHash(t *testing.T) {
	plain := New(Config{CacheDir: "cache"})
	if got, want := plain.chapterCachePath(1), filepath.Join("cache", "chapter_0001.mp3"); got != want {
		t.Errorf("chapterCachePath without dictionary = %q, want %q", got, want)
	}
	if got, want := plain.chunkCachePath(1, 2), filepath.Join("cache", "chapter_0001_chunk_002.mp3"); got != want {
		t.Errorf("chunkCachePath without dictionary = %q, want %q", got, want)
	}

	withDict := New(Config{CacheDir: "cache", Pronunciations: mustDict(t, "Gaizka = gaisca\n")})
	changedDict := New(Config{CacheDir: "cache", Pronunciations: mustDict(t, "Gaizka = gaiska\n")})
	if withDict.chapterCachePath(1) == plain.chapterCachePath(1) {
		t.Error("cache path with dictionary should differ from plain cache path")
	}
	if withDict.chapterCachePath(1) == changedDict.chapterCachePath(1) {
		t.Error("cache path should change when the dictionary changes")
	}
	if withDict.chunkCachePath(1, 2) == changedDict.chunkCachePath(1, 2) {
		t.Error("chunk cache path should change when the dictionary changes")
	}
}

func TestConvertAppliesPronunciationsAndCachesByDictionary(t *testing.T) {
	t.Chdir(t.TempDir())
	cacheDir := filepath.Join(t.TempDir(), "cache")
	book := &model.Book{
		Title: "Libro",
		Chapters: []model.Chapter{
			{Index: 0, Title: "Uno", Text: "Gaizka llegó a casa."},
		},
	}
	convert := func(fake *fakeSynthesizer, dict *pronunciation.Dictionary) {
		t.Helper()
		conv := New(Config{
			Synthesizer:    fake,
			CacheDir:       cacheDir,
			KeepTemp:       true,
			Format:         FormatDirectory,
			OutputPath:     filepath.Join(t.TempDir(), "out"),
			Pronunciations: dict,
		})
		if _, err := conv.Convert(context.Background(), book, []int{0}); err != nil {
			t.Fatalf("Convert error = %v", err)
		}
	}

	// Without a dictionary the text reaches the synthesizer untouched.
	plain := &fakeSynthesizer{}
	convert(plain, nil)
	if len(plain.texts) != 1 || plain.texts[0] != "Gaizka llegó a casa." {
		t.Fatalf("without dictionary synthesized %v", plain.texts)
	}

	// With a dictionary the correction is applied, and the plain cached
	// audio is not reused.
	dict := mustDict(t, "Gaizka = gaisca\n")
	withDict := &fakeSynthesizer{}
	convert(withDict, dict)
	if len(withDict.texts) != 1 || withDict.texts[0] != "gaisca llegó a casa." {
		t.Fatalf("with dictionary synthesized %v", withDict.texts)
	}

	// Same dictionary again: cached audio is reused, nothing synthesized.
	again := &fakeSynthesizer{}
	convert(again, dict)
	if len(again.texts) != 0 {
		t.Fatalf("same dictionary should hit the cache, synthesized %v", again.texts)
	}

	// Changed dictionary: stale audio must not be served.
	changed := &fakeSynthesizer{}
	convert(changed, mustDict(t, "Gaizka = gaiska\n"))
	if len(changed.texts) != 1 || changed.texts[0] != "gaiska llegó a casa." {
		t.Fatalf("changed dictionary synthesized %v", changed.texts)
	}
}
