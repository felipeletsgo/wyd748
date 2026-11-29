package lang

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestLoadRejectsEmptyTextAndExtraTabAndHandlesTemplateEdges(t *testing.T) {
	for name, en := range map[string]string{
		"whitespace text": "A\t   \n",
		"extra tab":       "A\tfirst\tsecond\n",
	} {
		if _, err := Load(writeCatalog(t, en, "")); err == nil {
			t.Fatalf("%s: Load accepted malformed catalog row", name)
		}
	}

	// Tie-break equal-length templates by key and deduplicate identical fixed English text by lowest key.
	dir := writeCatalog(t,
		"\xef\xbb\xbfB_Key\tSame fixed text.\nA_Key\tSame fixed text.\nZ_Tpl\tGain %d gold.\nA_Tpl\tLose %d gold.\nAccented_Tpl\tCafé %d.\n",
		"A_Key\tTexto A.\nB_Key\tTexto B.\nA_Tpl\tPerdeu %d gold.\nZ_Tpl\tGanhou %d gold.\n")
	c, err := Load(dir)
	if err != nil {
		t.Fatalf("Load valid edge catalog: %v", err)
	}
	if got := c.Translate(Portuguese, "Same fixed text."); got != "Texto A." {
		t.Fatalf("duplicate English text resolved to %q, want %q", got, "Texto A.")
	}
	if got := c.Translate(Portuguese, "Lose 7 gold."); got != "Perdeu 7 gold." {
		t.Fatalf("template A_Tpl translated to %q", got)
	}

	if got := templatePattern("Caf\xe9 %d"); got != nil {
		t.Fatalf("templatePattern with invalid UTF-8 byte compiled to %v, want nil", got)
	}

	orphan := &Catalog{
		templates: []template{{key: "MissingKey", pattern: templatePattern("Need %d sapphires.")}},
	}
	if got := orphan.Translate(Portuguese, "Need 10 sapphires."); got != "Need 10 sapphires." {
		t.Fatalf("orphan template Translate = %q, want unchanged input", got)
	}
}

func TestDefaultInProcessAncestorWalkAndInvalidCandidate(t *testing.T) {
	savedCatalog := defaultCatalog
	t.Cleanup(func() {
		defaultCatalog = savedCatalog
		defaultOnce = sync.Once{}
		if savedCatalog != nil {
			defaultOnce.Do(func() {})
		}
	})

	// Walk from an isolated temporary directory all the way to the filesystem root without finding DefaultDir.
	t.Chdir(t.TempDir())
	defaultCatalog = nil
	defaultOnce = sync.Once{}
	if got := Default(); got != nil {
		t.Fatalf("Default() in empty temp hierarchy = %v, want nil", got)
	}

	// Candidate directory has en.txt without pt.txt, so Load fails and Default returns nil.
	brokenRoot := t.TempDir()
	candidateDir := filepath.Join(brokenRoot, filepath.FromSlash(DefaultDir))
	if err := os.MkdirAll(candidateDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(candidateDir, "en.txt"), []byte("A\tHello.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(brokenRoot)
	defaultCatalog = nil
	defaultOnce = sync.Once{}
	if got := Default(); got != nil {
		t.Fatalf("Default() with incomplete candidate catalog = %v, want nil", got)
	}
}
