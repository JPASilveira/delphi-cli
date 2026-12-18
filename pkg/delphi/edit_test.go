package delphi

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func copyFixture(t *testing.T, relSrc string) (string, []byte) {
	t.Helper()
	raw, err := os.ReadFile(relSrc)
	if err != nil {
		t.Fatalf("read fixture %s: %v", relSrc, err)
	}
	dst := filepath.Join(t.TempDir(), filepath.Base(relSrc))
	if err := os.WriteFile(dst, raw, 0644); err != nil {
		t.Fatalf("write temp fixture: %v", err)
	}
	return dst, raw
}

func TestReadRange(t *testing.T) {
	pasPath := filepath.Join("..", "..", "test-data", "UExemplo.pas")

	t.Run("reads accented lines without CR", func(t *testing.T) {
		res, err := ReadRange(pasPath, ReadRangeOptions{Start: 32, End: 33})
		if err != nil {
			t.Fatalf("ReadRange failed: %v", err)
		}
		if res.TotalLines != 56 || res.StartLine != 32 || res.EndLine != 33 {
			t.Errorf("range metadata = %+v", res)
		}
		if res.Encoding != EncodingCP1252 || res.EOL != EOLCRLF {
			t.Errorf("encoding/eol = %s/%s", res.Encoding, res.EOL)
		}
		if !strings.Contains(res.Content, "Gerando Produção Automática...") {
			t.Errorf("missing expected accented string in %q", res.Content)
		}
		if strings.Contains(res.Content, "\r") {
			t.Errorf("returned content should not contain CR")
		}
	})

	t.Run("limit and numbered", func(t *testing.T) {
		res, err := ReadRange(pasPath, ReadRangeOptions{Start: 32, Limit: 2, Numbered: true})
		if err != nil {
			t.Fatalf("ReadRange(limit) failed: %v", err)
		}
		if res.StartLine != 32 || res.EndLine != 33 {
			t.Errorf("Start/End = %d/%d, want 32/33", res.StartLine, res.EndLine)
		}
		if !strings.HasPrefix(res.Content, "32: ") || !strings.Contains(res.Content, "\n33: ") {
			t.Errorf("numbered output malformed: %q", res.Content)
		}

		if _, err := ReadRange(pasPath, ReadRangeOptions{Start: 1, End: 5, Limit: 2}); err == nil {
			t.Errorf("expected error when both End and Limit are set")
		}
	})

	t.Run("out of bounds and empty file", func(t *testing.T) {
		if _, err := ReadRange(pasPath, ReadRangeOptions{Start: 100}); err == nil {
			t.Errorf("expected error for Start > TotalLines")
		}

		empty := filepath.Join(t.TempDir(), "empty.pas")
		if err := os.WriteFile(empty, nil, 0644); err != nil {
			t.Fatal(err)
		}
		res, err := ReadRange(empty, ReadRangeOptions{Start: 1})
		if err != nil {
			t.Fatalf("ReadRange(empty) failed: %v", err)
		}
		if res.TotalLines != 0 || res.StartLine != 0 || res.EndLine != 0 || res.Content != "" {
			t.Errorf("ReadRange(empty) = %+v", res)
		}
	})
}

func TestReplace(t *testing.T) {
	t.Run("exact replacement on UExemplo.pas preserves untouched bytes", func(t *testing.T) {
		dst, orig := copyFixture(t, filepath.Join("..", "..", "test-data", "UExemplo.pas"))

		res, err := Replace(dst, []ReplaceEdit{{
			Old: "Gerando Produção Automática...",
			New: "Gerando Produção Automática (v2)...",
		}}, false)
		if err != nil {
			t.Fatalf("Replace failed: %v", err)
		}
		if res.Replacements != 1 || !reflect.DeepEqual(res.LinesChanged, []int{32}) || res.Encoding != EncodingCP1252 || res.EOL != EOLCRLF {
			t.Errorf("ReplaceResult = %+v", res)
		}

		updated, err := os.ReadFile(dst)
		if err != nil {
			t.Fatal(err)
		}
		oldCP1252, _ := EncodeString("Gerando Produção Automática...", EncodingCP1252, false)
		newCP1252, _ := EncodeString("Gerando Produção Automática (v2)...", EncodingCP1252, false)
		expected := bytes.Replace(orig, oldCP1252, newCP1252, 1)
		if !bytes.Equal(updated, expected) {
			t.Errorf("untouched bytes changed in UExemplo.pas (got len %d, want len %d)", len(updated), len(expected))
		}
	})

	t.Run("not found, ambiguous, all, empty old", func(t *testing.T) {
		target := filepath.Join(t.TempDir(), "dup.pas")
		if err := os.WriteFile(target, []byte("a := 'Ação';\r\nb := 'Ação';\r\n"), 0644); err != nil {
			t.Fatal(err)
		}
		// Ensure file is CP1252
		if _, err := WriteTextFile(target, "a := 'Ação';\nb := 'Ação';\n", WriteOptions{}); err != nil {
			t.Fatal(err)
		}

		if _, err := Replace(target, []ReplaceEdit{{Old: "", New: "x"}}, false); err == nil {
			t.Errorf("expected error for empty Old")
		}
		if _, err := Replace(target, []ReplaceEdit{{Old: "inexistente", New: "x"}}, false); err == nil {
			t.Errorf("expected error for 0 matches")
		}
		_, err := Replace(target, []ReplaceEdit{{Old: "Ação", New: "Ações"}}, false)
		if err == nil || !strings.Contains(err.Error(), "2") || !strings.Contains(err.Error(), "1") {
			t.Errorf("expected ambiguity error with count and lines, got %v", err)
		}

		res, err := Replace(target, []ReplaceEdit{{Old: "Ação", New: "Ações", All: true}}, false)
		if err != nil {
			t.Fatalf("Replace(All) failed: %v", err)
		}
		if res.Replacements != 2 || !reflect.DeepEqual(res.LinesChanged, []int{1, 2}) {
			t.Errorf("Replace(All) = %+v", res)
		}
	})

	t.Run("atomic batch rolls back on failure", func(t *testing.T) {
		target := filepath.Join(t.TempDir(), "batch.pas")
		if _, err := WriteTextFile(target, "linha 1\nlinha 2\n", WriteOptions{}); err != nil {
			t.Fatal(err)
		}
		before, _ := os.ReadFile(target)

		_, err := Replace(target, []ReplaceEdit{
			{Old: "linha 1", New: "LINHA 1"},
			{Old: "nao existe", New: "X"},
		}, false)
		if err == nil {
			t.Fatal("expected batch error, got nil")
		}
		after, _ := os.ReadFile(target)
		if !bytes.Equal(before, after) {
			t.Errorf("file modified when second edit in batch failed")
		}
	})

	t.Run("mixed EOL and trailing newline preservation", func(t *testing.T) {
		dir := t.TempDir()
		mixed := filepath.Join(dir, "mixed.pas")
		mixedRaw, _ := EncodeString("um\r\ndois\ntrês\r\n", EncodingCP1252, false)
		if err := os.WriteFile(mixed, mixedRaw, 0644); err != nil {
			t.Fatal(err)
		}

		if _, err := Replace(mixed, []ReplaceEdit{{Old: "dois", New: "dois\nmeio"}}, false); err != nil {
			t.Fatalf("Replace mixed failed: %v", err)
		}
		gotMixed, _ := os.ReadFile(mixed)
		wantMixed, _ := EncodeString("um\r\ndois\r\nmeio\ntrês\r\n", EncodingCP1252, false)
		if !bytes.Equal(gotMixed, wantMixed) {
			t.Errorf("mixed EOL mismatch:\ngot:  %q\nwant: %q", string(gotMixed), string(wantMixed))
		}

		noTrail := filepath.Join(dir, "notrail.pas")
		if err := os.WriteFile(noTrail, []byte("a\r\nb"), 0644); err != nil {
			t.Fatal(err)
		}
		if _, err := Replace(noTrail, []ReplaceEdit{{Old: "b", New: "ç"}}, false); err != nil {
			t.Fatalf("Replace noTrail failed: %v", err)
		}
		gotNoTrail, _ := os.ReadFile(noTrail)
		wantNoTrail, _ := EncodeString("a\r\nç", EncodingCP1252, false)
		if !bytes.Equal(gotNoTrail, wantNoTrail) {
			t.Errorf("noTrail mismatch: got %x, want %x", gotNoTrail, wantNoTrail)
		}
	})

	t.Run("dry-run validates without writing", func(t *testing.T) {
		target := filepath.Join(t.TempDir(), "dry.pas")
		if _, err := WriteTextFile(target, "olá mundo\n", WriteOptions{}); err != nil {
			t.Fatal(err)
		}
		before, _ := os.ReadFile(target)

		res, err := Replace(target, []ReplaceEdit{{Old: "olá", New: "alô"}}, true)
		if err != nil {
			t.Fatalf("dry-run failed: %v", err)
		}
		if !res.DryRun || res.Replacements != 1 {
			t.Errorf("dry-run result = %+v", res)
		}
		after, _ := os.ReadFile(target)
		if !bytes.Equal(before, after) {
			t.Errorf("dry-run modified file")
		}
	})
}

func TestEditLines(t *testing.T) {
	t.Run("replace, insert-before, insert-after, delete", func(t *testing.T) {
		target := filepath.Join(t.TempDir(), "lines.pas")
		if _, err := WriteTextFile(target, "L1\nL2\nL3\nL4\n", WriteOptions{}); err != nil {
			t.Fatal(err)
		}

		res, err := EditLines(target, EditLinesOptions{
			Start:   2,
			End:     3,
			Mode:    ModeReplace,
			Content: "Ação\nProdução",
		})
		if err != nil {
			t.Fatalf("EditLines(replace) failed: %v", err)
		}
		if res.OldLines != 4 || res.NewLines != 4 || res.Encoding != EncodingCP1252 || res.EOL != EOLCRLF {
			t.Errorf("replace result = %+v", res)
		}

		if _, err := EditLines(target, EditLinesOptions{Start: 1, Mode: ModeInsertBefore, Content: "L0"}); err != nil {
			t.Fatalf("insert-before failed: %v", err)
		}
		if _, err := EditLines(target, EditLinesOptions{Start: 5, Mode: ModeInsertAfter, Content: "L5"}); err != nil {
			t.Fatalf("insert-after failed: %v", err)
		}
		resDel, err := EditLines(target, EditLinesOptions{Start: 2, End: 2, Mode: ModeDelete})
		if err != nil {
			t.Fatalf("delete failed: %v", err)
		}
		if resDel.OldLines != 6 || resDel.NewLines != 5 {
			t.Errorf("delete result = %+v", resDel)
		}

		got, _, _, err := ReadFileDecoded(target)
		if err != nil {
			t.Fatal(err)
		}
		want := "L0\r\nAção\r\nProdução\r\nL4\r\nL5\r\n"
		if got != want {
			t.Errorf("final content = %q, want %q", got, want)
		}
	})

	t.Run("empty file insert and delete all", func(t *testing.T) {
		empty := filepath.Join(t.TempDir(), "empty.pas")
		if err := os.WriteFile(empty, nil, 0644); err != nil {
			t.Fatal(err)
		}

		res, err := EditLines(empty, EditLinesOptions{Start: 1, Mode: ModeInsertBefore, Content: "unit Vazia;"})
		if err != nil {
			t.Fatalf("insert into empty failed: %v", err)
		}
		if res.OldLines != 0 || res.NewLines != 1 {
			t.Errorf("empty insert result = %+v", res)
		}

		resDel, err := EditLines(empty, EditLinesOptions{Start: 1, End: 1, Mode: ModeDelete})
		if err != nil {
			t.Fatalf("delete all failed: %v", err)
		}
		if resDel.NewLines != 0 {
			t.Errorf("delete all NewLines = %d, want 0", resDel.NewLines)
		}
		raw, _ := os.ReadFile(empty)
		if len(raw) != 0 {
			t.Errorf("expected 0-byte file after deleting all lines, got %q", string(raw))
		}
	})

	t.Run("mixed EOL and no trailing newline preservation", func(t *testing.T) {
		dir := t.TempDir()
		// CRLF-dominant mixed file: untouched LF on line 3 stays LF while replaced line 1 uses CRLF.
		mixedCRLF := filepath.Join(dir, "mixed_crlf.pas")
		if err := os.WriteFile(mixedCRLF, []byte("a\r\nb\r\nc\nd\r\n"), 0644); err != nil {
			t.Fatal(err)
		}
		if _, err := EditLines(mixedCRLF, EditLinesOptions{Start: 1, End: 1, Mode: ModeReplace, Content: "A1\nA2"}); err != nil {
			t.Fatalf("EditLines mixed CRLF failed: %v", err)
		}
		gotMixedCRLF, _ := os.ReadFile(mixedCRLF)
		if string(gotMixedCRLF) != "A1\r\nA2\r\nb\r\nc\nd\r\n" {
			t.Errorf("mixed CRLF result = %q, want %q", string(gotMixedCRLF), "A1\r\nA2\r\nb\r\nc\nd\r\n")
		}

		// LF-dominant mixed file: untouched CRLF on line 1 stays CRLF while replaced line 3 uses LF.
		mixedLF := filepath.Join(dir, "mixed_lf.pas")
		if err := os.WriteFile(mixedLF, []byte("a\r\nb\nc\n"), 0644); err != nil {
			t.Fatal(err)
		}
		if _, err := EditLines(mixedLF, EditLinesOptions{Start: 3, End: 3, Mode: ModeReplace, Content: "C1\nC2"}); err != nil {
			t.Fatalf("EditLines mixed LF failed: %v", err)
		}
		gotMixedLF, _ := os.ReadFile(mixedLF)
		if string(gotMixedLF) != "a\r\nb\nC1\nC2\n" {
			t.Errorf("mixed LF result = %q, want %q", string(gotMixedLF), "a\r\nb\nC1\nC2\n")
		}

		noTrail := filepath.Join(dir, "notrail.pas")
		if err := os.WriteFile(noTrail, []byte("a\r\nb\r\nc"), 0644); err != nil {
			t.Fatal(err)
		}
		if _, err := EditLines(noTrail, EditLinesOptions{Start: 2, End: 2, Mode: ModeDelete}); err != nil {
			t.Fatalf("delete middle noTrail failed: %v", err)
		}
		gotNoTrail, _ := os.ReadFile(noTrail)
		if string(gotNoTrail) != "a\r\nc" {
			t.Errorf("noTrail delete middle = %q, want %q", string(gotNoTrail), "a\r\nc")
		}

		// Deleting last line of a no-trailing-newline file must not add a trailing newline.
		if _, err := EditLines(noTrail, EditLinesOptions{Start: 2, End: 2, Mode: ModeDelete}); err != nil {
			t.Fatalf("delete last noTrail failed: %v", err)
		}
		gotAfterLastDel, _ := os.ReadFile(noTrail)
		if string(gotAfterLastDel) != "a" {
			t.Errorf("noTrail delete last = %q, want %q", string(gotAfterLastDel), "a")
		}

		// Blank-replacing last line of a no-trailing-newline file must not add a trailing newline.
		noTrailBlank := filepath.Join(dir, "notrail_blank.pas")
		if err := os.WriteFile(noTrailBlank, []byte("a\r\nb"), 0644); err != nil {
			t.Fatal(err)
		}
		if _, err := EditLines(noTrailBlank, EditLinesOptions{Start: 2, End: 2, Mode: ModeReplace, Content: ""}); err != nil {
			t.Fatalf("blank replace last noTrail failed: %v", err)
		}
		gotBlank, _ := os.ReadFile(noTrailBlank)
		if string(gotBlank) != "a" {
			t.Errorf("noTrail blank-replace last = %q, want %q", string(gotBlank), "a")
		}

		// Replacing and inserting after last line of no-trailing-newline file preserves absence of trailing newline.
		noTrailLast := filepath.Join(dir, "notrail_last.pas")
		if err := os.WriteFile(noTrailLast, []byte("a\r\nb"), 0644); err != nil {
			t.Fatal(err)
		}
		if _, err := EditLines(noTrailLast, EditLinesOptions{Start: 2, End: 2, Mode: ModeReplace, Content: "B"}); err != nil {
			t.Fatalf("replace last noTrail failed: %v", err)
		}
		if _, err := EditLines(noTrailLast, EditLinesOptions{Start: 2, Mode: ModeInsertAfter, Content: "C"}); err != nil {
			t.Fatalf("insert-after last noTrail failed: %v", err)
		}
		gotLast, _ := os.ReadFile(noTrailLast)
		if string(gotLast) != "a\r\nB\r\nC" {
			t.Errorf("noTrail replace+insert-after last = %q, want %q", string(gotLast), "a\r\nB\r\nC")
		}
	})

	t.Run("invalid bounds", func(t *testing.T) {
		target := filepath.Join(t.TempDir(), "bounds.pas")
		if err := os.WriteFile(target, []byte("a\r\nb\r\n"), 0644); err != nil {
			t.Fatal(err)
		}
		for _, tc := range []EditLinesOptions{
			{Start: 0, End: 1, Mode: ModeReplace, Content: "x"},
			{Start: 2, End: 1, Mode: ModeReplace, Content: "x"},
			{Start: 1, End: 5, Mode: ModeDelete},
			{Start: 1, End: 1, Mode: "bogus"},
		} {
			if _, err := EditLines(target, tc); err == nil {
				t.Errorf("expected error for %+v", tc)
			}
		}
	})
}
