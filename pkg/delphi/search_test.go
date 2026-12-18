package delphi

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSearchCP1252RealFixture(t *testing.T) {
	pasPath := filepath.Join("..", "..", "test-data", "UExemplo.pas")
	res, err := Search(SearchOptions{
		Pattern: "Produção Automática",
		Paths:   []string{pasPath},
	})
	if err != nil {
		t.Fatalf("Search failed: %v", err)
	}
	if res.TotalMatches != 2 || res.Truncated {
		t.Fatalf("unexpected result: total=%d truncated=%v", res.TotalMatches, res.Truncated)
	}
	if res.Matches[0].Line != 32 || res.Matches[0].Encoding != EncodingCP1252 || !strings.Contains(res.Matches[0].Text, "Gerando Produção Automática...") {
		t.Errorf("first match = %+v", res.Matches[0])
	}
}

func TestSearchCaseInsensitiveUnicode(t *testing.T) {
	pasPath := filepath.Join("..", "..", "test-data", "UExemplo.pas")
	res, err := Search(SearchOptions{
		Pattern:    "produção automática",
		Paths:      []string{pasPath},
		IgnoreCase: true,
	})
	if err != nil {
		t.Fatalf("Search(-i) failed: %v", err)
	}
	if res.TotalMatches != 2 {
		t.Errorf("expected 2 matches, got %d", res.TotalMatches)
	}
}

func TestSearchRegexAndContext(t *testing.T) {
	pasPath := filepath.Join("..", "..", "test-data", "UExemplo.pas")
	res, err := Search(SearchOptions{
		Pattern: `Gerando .*Automática`,
		Paths:   []string{pasPath},
		Regex:   true,
		Context: 1,
	})
	if err != nil {
		t.Fatalf("Search(regex) failed: %v", err)
	}
	if res.TotalMatches != 1 {
		t.Fatalf("expected 1 match, got %d", res.TotalMatches)
	}
	m := res.Matches[0]
	if m.Line != 32 || len(m.Before) != 1 || len(m.After) != 1 {
		t.Errorf("match with context = %+v", m)
	}
}

func TestSearchDirectoryWalk(t *testing.T) {
	root := t.TempDir()
	mustWrite := func(rel string, data []byte) string {
		full := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, data, 0644); err != nil {
			t.Fatal(err)
		}
		return full
	}

	cp1252Bytes, _ := EncodeString("ShowMessage('Ação concluída');\r\n", EncodingCP1252, false)
	mustWrite("src/UForm.PAS", cp1252Bytes)
	mustWrite("src/notes.txt", cp1252Bytes)
	dfmPath := mustWrite("src/UForm.dfm", cp1252Bytes)
	mustWrite(".git/ignored.pas", cp1252Bytes)
	mustWrite("node_modules/ignored.pas", cp1252Bytes)
	mustWrite("src/binary.pas", append([]byte{0x00, 0x01, 0x02}, cp1252Bytes...))
	mustWrite("src/empty.pas", nil)

	res, err := Search(SearchOptions{
		Pattern:    "Ação concluída",
		Paths:      []string{root, dfmPath},
		Extensions: []string{".pas"},
	})
	if err != nil {
		t.Fatalf("Search(dir) failed: %v", err)
	}
	if res.TotalMatches != 2 {
		t.Fatalf("expected 2 matches (UForm.PAS from dir + explicit UForm.dfm), got %d: %+v", res.TotalMatches, res.Matches)
	}
	for _, m := range res.Matches {
		if strings.Contains(m.File, ".git") || strings.Contains(m.File, "node_modules") || strings.Contains(m.File, "binary") || strings.Contains(m.File, "notes.txt") {
			t.Errorf("unexpected file matched: %s", m.File)
		}
	}
}

func TestSearchMaxMatchesTruncation(t *testing.T) {
	target := filepath.Join(t.TempDir(), "many.pas")
	if _, err := WriteTextFile(target, "Ação 1\nAção 2\nAção 3\nAção 4\nAção 5\n", WriteOptions{}); err != nil {
		t.Fatal(err)
	}
	res, err := Search(SearchOptions{
		Pattern:    "Ação",
		Paths:      []string{target},
		MaxMatches: 2,
	})
	if err != nil {
		t.Fatalf("Search(max) failed: %v", err)
	}
	if res.TotalMatches != 2 || !res.Truncated || len(res.Matches) != 2 {
		t.Errorf("MaxMatches result = %+v", res)
	}
}

func TestSearchDirectoryWalkSkipsSymlinks(t *testing.T) {
	root := t.TempDir()
	extDir := t.TempDir()
	cp1252Bytes, _ := EncodeString("ShowMessage('Ação');\r\n", EncodingCP1252, false)
	if err := os.WriteFile(filepath.Join(root, "real.pas"), cp1252Bytes, 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(extDir, filepath.Join(root, "dir_link")); err != nil {
		t.Skipf("symlinks unsupported: %v", err)
	}
	if err := os.Symlink(filepath.Join(root, "does_not_exist"), filepath.Join(root, "broken_link")); err != nil {
		t.Skipf("symlinks unsupported: %v", err)
	}

	res, err := Search(SearchOptions{
		Pattern: "Ação",
		Paths:   []string{root},
	})
	if err != nil {
		t.Fatalf("Search with symlinks failed: %v", err)
	}
	if res.TotalMatches != 1 {
		t.Errorf("expected 1 match, got %d (%+v)", res.TotalMatches, res.Matches)
	}
}

func TestSearchValidation(t *testing.T) {
	if _, err := Search(SearchOptions{Pattern: "", Paths: []string{"."}}); err == nil {
		t.Errorf("expected error for empty pattern")
	}
	if _, err := Search(SearchOptions{Pattern: "abc", Paths: nil}); err == nil {
		t.Errorf("expected error for empty paths")
	}
	if _, err := Search(SearchOptions{Pattern: "[invalid", Paths: []string{"."}, Regex: true}); err == nil {
		t.Errorf("expected error for invalid regex")
	}
}
