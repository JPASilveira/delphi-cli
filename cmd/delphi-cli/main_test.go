package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func runCLI(args []string, stdin string) (int, string, string) {
	var out, errBuf bytes.Buffer
	code := Run(args, strings.NewReader(stdin), &out, &errBuf)
	return code, out.String(), errBuf.String()
}

func decodeJSONMap(t *testing.T, raw string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		t.Fatalf("invalid JSON %q: %v", raw, err)
	}
	return m
}

func copyTestData(t *testing.T, name string) string {
	t.Helper()
	src := filepath.Join("..", "..", "test-data", name)
	raw, err := os.ReadFile(src)
	if err != nil {
		t.Fatalf("read %s: %v", src, err)
	}
	dst := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(dst, raw, 0644); err != nil {
		t.Fatal(err)
	}
	return dst
}

func TestReorderArgs(t *testing.T) {
	got := reorderArgs([]string{"file.pas", "--start", "1", "--end", "5", "--numbered"}, map[string]bool{"numbered": true})
	want := []string{"--start", "1", "--end", "5", "--numbered", "file.pas"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("reorderArgs = %#v, want %#v", got, want)
	}

	gotDash := reorderArgs([]string{"--", "-1", "file.pas"}, map[string]bool{"i": true})
	wantDash := []string{"--", "-1", "file.pas"}
	if !reflect.DeepEqual(gotDash, wantDash) {
		t.Errorf("reorderArgs(--) = %#v, want %#v", gotDash, wantDash)
	}

	gotReplace := reorderArgs([]string{"file.pas", "--old", "a", "--new", "b", "--dry-run"}, map[string]bool{"dry-run": true})
	wantReplace := []string{"--old", "a", "--new", "b", "--dry-run", "file.pas"}
	if !reflect.DeepEqual(gotReplace, wantReplace) {
		t.Errorf("reorderArgs(replace) = %#v, want %#v", gotReplace, wantReplace)
	}
}

func TestCLIDetect(t *testing.T) {
	pas := filepath.Join("..", "..", "test-data", "UExemplo.pas")
	code, out, _ := runCLI([]string{"detect", pas}, "")
	if code != 0 {
		t.Fatalf("exit=%d out=%s", code, out)
	}
	m := decodeJSONMap(t, out)
	if m["success"] != true || m["encoding"] != "windows-1252" || m["eol"] != "crlf" || m["lines"] != float64(56) {
		t.Errorf("detect response = %#v", m)
	}
}

func TestCLIReadJSONAndRaw(t *testing.T) {
	pas := filepath.Join("..", "..", "test-data", "UExemplo.pas")

	code, out, _ := runCLI([]string{"read", pas, "--start", "32", "--end", "33"}, "")
	if code != 0 {
		t.Fatalf("read JSON exit=%d out=%s", code, out)
	}
	m := decodeJSONMap(t, out)
	if m["success"] != true || m["start_line"] != float64(32) || m["end_line"] != float64(33) {
		t.Errorf("read JSON = %#v", m)
	}
	content, _ := m["content"].(string)
	if !strings.Contains(content, "Gerando Produção Automática...") {
		t.Errorf("read JSON content missing accent: %q", content)
	}

	code, rawOut, _ := runCLI([]string{"read", pas, "--start", "32", "--limit", "2", "--numbered", "--raw"}, "")
	if code != 0 {
		t.Fatalf("read raw exit=%d out=%s", code, rawOut)
	}
	if !strings.HasPrefix(rawOut, "32: ") || !strings.Contains(rawOut, "Produção Automática") {
		t.Errorf("read raw = %q", rawOut)
	}
}

func TestCLISearchJSONAndRaw(t *testing.T) {
	pas := filepath.Join("..", "..", "test-data", "UExemplo.pas")

	code, out, _ := runCLI([]string{"search", "produção automática", pas, "-i"}, "")
	if code != 0 {
		t.Fatalf("search JSON exit=%d out=%s", code, out)
	}
	m := decodeJSONMap(t, out)
	if m["success"] != true || m["total_matches"].(float64) != 2 {
		t.Errorf("search JSON = %#v", m)
	}

	code, rawOut, _ := runCLI([]string{"search", "--raw", "Produção Automática", pas}, "")
	if code != 0 {
		t.Fatalf("search raw exit=%d out=%s", code, rawOut)
	}
	if !strings.Contains(rawOut, ":32:") || !strings.Contains(rawOut, "Gerando Produção Automática...") {
		t.Errorf("search raw = %q", rawOut)
	}

	// Context lines in --raw mode must print "-" prefixed context and "--" between blocks.
	code, ctxRaw, _ := runCLI([]string{"search", "--raw", "--context", "1", "Produção Automática", pas}, "")
	if code != 0 {
		t.Fatalf("search raw context exit=%d out=%s", code, ctxRaw)
	}
	if !strings.Contains(ctxRaw, "-31-") || !strings.Contains(ctxRaw, ":32:") || !strings.Contains(ctxRaw, "-33-") || !strings.Contains(ctxRaw, "\n--\n") {
		t.Errorf("search raw with context missing expected lines/separator:\n%s", ctxRaw)
	}

	// "--" terminator with dash-prefixed search pattern succeeds on a real file.
	dashFile := filepath.Join(t.TempDir(), "dash.pas")
	runCLI([]string{"write", dashFile, "--content", "x := -1;\n"}, "")
	code, dashOut, _ := runCLI([]string{"search", "--", "-1", dashFile}, "")
	if code != 0 {
		t.Fatalf("search -- -1 exit=%d out=%s", code, dashOut)
	}
	dashMap := decodeJSONMap(t, dashOut)
	if dashMap["success"] != true || dashMap["total_matches"] != float64(1) {
		t.Errorf("search -- -1 = %#v", dashMap)
	}
}

type blockingReader struct{}

func (blockingReader) Read([]byte) (int, error) {
	panic("stdin should not be read before validating --mode")
}

func TestCLIReplaceModes(t *testing.T) {
	t.Run("old and new flags on UExemplo.pas copy", func(t *testing.T) {
		pas := copyTestData(t, "UExemplo.pas")
		code, out, _ := runCLI([]string{"replace", pas, "--old", "Gerando Produção Automática...", "--new", "Gerando Produção Automática (OK)..."}, "")
		if code != 0 {
			t.Fatalf("replace exit=%d out=%s", code, out)
		}
		m := decodeJSONMap(t, out)
		if m["success"] != true || m["replacements"] != float64(1) || m["encoding"] != "windows-1252" {
			t.Errorf("replace response = %#v", m)
		}
	})

	t.Run("empty --new deletes matched text explicitly", func(t *testing.T) {
		target := filepath.Join(t.TempDir(), "empty_new.pas")
		runCLI([]string{"write", target, "--content", "hello world\n"}, "")
		code, out, _ := runCLI([]string{"replace", target, "--old", " world", "--new", ""}, "")
		if code != 0 {
			t.Fatalf("replace empty --new exit=%d out=%s", code, out)
		}
		_, rawOut, _ := runCLI([]string{"read", target, "--raw"}, "")
		if rawOut != "hello\n" {
			t.Errorf("after empty --new = %q, want %q", rawOut, "hello\n")
		}
	})

	t.Run("old-file and new-file", func(t *testing.T) {
		dir := t.TempDir()
		target := filepath.Join(dir, "u.pas")
		runCLI([]string{"write", target, "--content", "ShowMessage('Ação antiga');\n"}, "")

		oldF := filepath.Join(dir, "old.txt")
		newF := filepath.Join(dir, "new.txt")
		_ = os.WriteFile(oldF, []byte("Ação antiga"), 0644)
		_ = os.WriteFile(newF, []byte("Ação nova"), 0644)

		code, out, _ := runCLI([]string{"replace", target, "--old-file", oldF, "--new-file", newF}, "")
		if code != 0 {
			t.Fatalf("replace files exit=%d out=%s", code, out)
		}
		_, readOut, _ := runCLI([]string{"read", target, "--raw"}, "")
		if !strings.Contains(readOut, "Ação nova") {
			t.Errorf("read after replace = %q", readOut)
		}
	})

	t.Run("stdin-json single and batch", func(t *testing.T) {
		dir := t.TempDir()
		target := filepath.Join(dir, "batch.pas")
		runCLI([]string{"write", target, "--content", "a := 'Um';\nb := 'Dois';\n"}, "")

		code, out, _ := runCLI([]string{"replace", target, "--stdin-json"}, `{"old": "'Um'", "new": "'Ação'"}`)
		if code != 0 {
			t.Fatalf("stdin-json single exit=%d out=%s", code, out)
		}

		code, out, _ = runCLI([]string{"replace", target, "--stdin-json"}, `{"edits": [{"old": "'Ação'", "new": "'Primeiro'"}, {"old": "'Dois'", "new": "'Segundo ç'"}]}`)
		if code != 0 {
			t.Fatalf("stdin-json batch exit=%d out=%s", code, out)
		}
		m := decodeJSONMap(t, out)
		if m["success"] != true || m["replacements"] != float64(2) {
			t.Errorf("batch response = %#v", m)
		}
	})

	t.Run("stdin-json batch rejects missing new, unknown fields, and respects top-level all", func(t *testing.T) {
		dir := t.TempDir()
		target := filepath.Join(dir, "safe.pas")
		runCLI([]string{"write", target, "--content", "ShowMessage('Ação');\nShowMessage('Ação');\n"}, "")
		before, _ := os.ReadFile(target)

		// Missing "new" in batch item must fail and NOT delete matched code.
		code, out, _ := runCLI([]string{"replace", target, "--stdin-json"}, `{"edits": [{"old": "ShowMessage('Ação');", "all": true}]}`)
		if code != 1 {
			t.Fatalf("missing new in batch should fail, got exit=%d out=%s", code, out)
		}
		afterMissing, _ := os.ReadFile(target)
		if !bytes.Equal(before, afterMissing) {
			t.Fatalf("file was mutated on missing 'new' in batch")
		}

		// Misspelled key ("replacement" instead of "new") must fail via DisallowUnknownFields.
		code, out, _ = runCLI([]string{"replace", target, "--stdin-json"}, `{"edits": [{"old": "ShowMessage('Ação');", "replacement": "X", "all": true}]}`)
		if code != 1 {
			t.Fatalf("unknown field in batch should fail, got exit=%d out=%s", code, out)
		}
		afterTypo, _ := os.ReadFile(target)
		if !bytes.Equal(before, afterTypo) {
			t.Fatalf("file was mutated on unknown field in batch")
		}

		// Top-level "all": true applies to batch edits.
		code, out, _ = runCLI([]string{"replace", target, "--stdin-json"}, `{"all": true, "edits": [{"old": "Ação", "new": "OK"}]}`)
		if code != 0 {
			t.Fatalf("top-level all in batch failed: exit=%d out=%s", code, out)
		}
		m := decodeJSONMap(t, out)
		if m["replacements"] != float64(2) {
			t.Errorf("expected 2 replacements with top-level all, got %#v", m)
		}
	})

	t.Run("ambiguous match returns success false with line numbers", func(t *testing.T) {
		dir := t.TempDir()
		target := filepath.Join(dir, "dup.pas")
		runCLI([]string{"write", target, "--content", "x := 'Ação';\ny := 'Ação';\n"}, "")

		code, out, _ := runCLI([]string{"replace", target, "--old", "Ação", "--new", "B"}, "")
		if code != 1 {
			t.Fatalf("expected exit 1, got %d (%s)", code, out)
		}
		m := decodeJSONMap(t, out)
		if success, ok := m["success"]; !ok || success != false {
			t.Errorf("expected explicit success=false in %s", out)
		}
		errMsg, _ := m["error"].(string)
		if !strings.Contains(errMsg, "1") || !strings.Contains(errMsg, "2") {
			t.Errorf("expected line numbers in error: %q", errMsg)
		}
	})
}

func TestCLIEditLinesValidatesModeBeforeStdin(t *testing.T) {
	target := filepath.Join(t.TempDir(), "u.pas")
	runCLI([]string{"write", target, "--content", "L1\n"}, "")

	var out, errBuf bytes.Buffer
	code := Run([]string{"edit-lines", target, "--start", "1", "--mode", "bogus"}, blockingReader{}, &out, &errBuf)
	if code != 1 {
		t.Fatalf("expected exit 1 for bogus mode, got %d (%s)", code, out.String())
	}
	m := decodeJSONMap(t, out.String())
	if m["success"] != false || !strings.Contains(m["error"].(string), "unsupported mode") {
		t.Errorf("unexpected response: %#v", m)
	}
}

func TestCLISubcommandHelpExitsZero(t *testing.T) {
	for _, cmd := range []string{"detect", "read", "search", "replace", "edit-lines", "write"} {
		for _, flagName := range []string{"-h", "--help"} {
			code, out, _ := runCLI([]string{cmd, flagName}, "")
			if code != 0 {
				t.Errorf("%s %s: exit = %d, want 0 (out=%s)", cmd, flagName, code, out)
			}
			if !strings.Contains(out, "Usage: delphi-cli") {
				t.Errorf("%s %s: expected usage text, got %q", cmd, flagName, out)
			}
		}
	}
}

func TestCLIEditLines(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "edit.pas")
	runCLI([]string{"write", target, "--content", "L1\nL2\nL3\n"}, "")

	code, out, _ := runCLI([]string{"edit-lines", target, "--start", "2", "--end", "2", "--content", "Linha Ação"}, "")
	if code != 0 {
		t.Fatalf("edit-lines replace exit=%d out=%s", code, out)
	}
	code, out, _ = runCLI([]string{"edit-lines", target, "--start", "1", "--mode", "insert-before", "--stdin"}, "Cabeçalho ç")
	if code != 0 {
		t.Fatalf("edit-lines insert-before exit=%d out=%s", code, out)
	}
	code, out, _ = runCLI([]string{"edit-lines", target, "--start", "4", "--mode", "delete"}, "")
	if code != 0 {
		t.Fatalf("edit-lines delete exit=%d out=%s", code, out)
	}
	_, rawOut, _ := runCLI([]string{"read", target, "--raw"}, "")
	if rawOut != "Cabeçalho ç\nL1\nLinha Ação\n" {
		t.Errorf("final rawOut = %q", rawOut)
	}

	empty := filepath.Join(dir, "empty.pas")
	_ = os.WriteFile(empty, nil, 0644)
	code, out, _ = runCLI([]string{"edit-lines", empty, "--start", "1", "--mode", "insert-after", "--content", "unit Empty;"}, "")
	if code != 0 {
		t.Fatalf("empty edit-lines exit=%d out=%s", code, out)
	}
}

func TestCLIWrite(t *testing.T) {
	dir := t.TempDir()

	cpFile := filepath.Join(dir, "cp.pas")
	code, out, _ := runCLI([]string{"write", cpFile}, "unit CP;\n// Ação\nend.\n")
	if code != 0 {
		t.Fatalf("write stdin exit=%d out=%s", code, out)
	}
	m := decodeJSONMap(t, out)
	if m["success"] != true || m["encoding"] != "windows-1252" || m["eol"] != "crlf" {
		t.Errorf("write cp response = %#v", m)
	}

	bomFile := filepath.Join(dir, "bom.pas")
	code, out, _ = runCLI([]string{"write", bomFile, "--encoding", "utf-8-bom", "--eol", "lf", "--content", "Ação\n"}, "")
	if code != 0 {
		t.Fatalf("write utf-8-bom exit=%d out=%s", code, out)
	}
	m = decodeJSONMap(t, out)
	if m["success"] != true || m["encoding"] != "utf-8" || m["has_bom"] != true || m["eol"] != "lf" {
		t.Errorf("write bom response = %#v", m)
	}

	badFile := filepath.Join(dir, "bad.pas")
	code, out, _ = runCLI([]string{"write", badFile, "--content", "seta → aqui\n"}, "")
	if code != 1 {
		t.Fatalf("expected exit 1 on unencodable rune, got %d (%s)", code, out)
	}
	m = decodeJSONMap(t, out)
	if m["success"] != false || !strings.Contains(m["error"].(string), "U+2192") {
		t.Errorf("bad write response = %#v", m)
	}
}

func TestCLIErrorJSONAlwaysHasSuccessFalse(t *testing.T) {
	cases := [][]string{
		{"detect", "/nonexistent/path/file.pas"},
		{"unknown-cmd"},
		{"read", "--bogus-flag", "file.pas"},
		{"search", "--", "-1", "/nonexistent/file.pas"},
	}
	for _, args := range cases {
		code, out, _ := runCLI(args, "")
		if code != 1 {
			t.Errorf("args %v: exit = %d, want 1", args, code)
		}
		m := decodeJSONMap(t, out)
		val, exists := m["success"]
		if !exists || val != false {
			t.Errorf("args %v: expected explicit success=false in %s", args, out)
		}
		if errStr, _ := m["error"].(string); errStr == "" {
			t.Errorf("args %v: expected non-empty error in %s", args, out)
		}
	}
}
