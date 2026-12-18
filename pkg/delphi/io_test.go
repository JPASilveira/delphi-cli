package delphi

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestDetectFileRealFixtures(t *testing.T) {
	pasInfo, err := DetectFile(filepath.Join("..", "..", "test-data", "UExemplo.pas"))
	if err != nil {
		t.Fatalf("DetectFile(UExemplo.pas) failed: %v", err)
	}
	if pasInfo.Encoding != EncodingCP1252 || pasInfo.HasBOM || pasInfo.ASCIIOnly || pasInfo.EOL != EOLCRLF || pasInfo.Lines != 56 || pasInfo.Bytes != 1185 {
		t.Errorf("UExemplo.pas info = %+v", pasInfo)
	}

	dfmInfo, err := DetectFile(filepath.Join("..", "..", "test-data", "UExemplo.dfm"))
	if err != nil {
		t.Fatalf("DetectFile(UExemplo.dfm) failed: %v", err)
	}
	if dfmInfo.Encoding != EncodingCP1252 || dfmInfo.HasBOM || !dfmInfo.ASCIIOnly || dfmInfo.EOL != EOLCRLF || dfmInfo.Lines != 27 || dfmInfo.Bytes != 575 {
		t.Errorf("UExemplo.dfm info = %+v", dfmInfo)
	}
}

func TestWriteTextFileDefaultsForNewFile(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "UNovo.pas")
	content := "unit UNovo;\nbegin\n  ShowMessage('Ação');\nend.\n"

	res, err := WriteTextFile(target, content, WriteOptions{})
	if err != nil {
		t.Fatalf("WriteTextFile failed: %v", err)
	}
	if res.Encoding != EncodingCP1252 || res.EOL != EOLCRLF || res.HasBOM || res.Lines != 4 {
		t.Errorf("WriteResult = %+v", res)
	}

	raw, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("ReadFile failed: %v", err)
	}
	if !bytes.Contains(raw, []byte("A\xe7\xe3o")) {
		t.Errorf("expected CP1252 bytes for Ação, got %x", raw)
	}
	if bytes.Count(raw, []byte("\r\n")) != 4 {
		t.Errorf("expected 4 CRLF line endings, got %d", bytes.Count(raw, []byte("\r\n")))
	}
}

func TestWriteTextFilePreservesExistingMetadata(t *testing.T) {
	t.Run("pure ASCII LF stays windows-1252 LF", func(t *testing.T) {
		dir := t.TempDir()
		target := filepath.Join(dir, "ascii.pas")
		if err := os.WriteFile(target, []byte("unit A;\nend.\n"), 0644); err != nil {
			t.Fatal(err)
		}

		res, err := WriteTextFile(target, "unit A;\n// Ação\nend.\n", WriteOptions{})
		if err != nil {
			t.Fatalf("WriteTextFile failed: %v", err)
		}
		if res.Encoding != EncodingCP1252 || res.EOL != EOLLF || res.HasBOM {
			t.Errorf("WriteResult = %+v", res)
		}
		raw, _ := os.ReadFile(target)
		if bytes.Contains(raw, []byte("\r\n")) {
			t.Errorf("unexpected CRLF in LF file")
		}
		if !bytes.Contains(raw, []byte("A\xe7\xe3o")) {
			t.Errorf("expected CP1252 bytes, got %x", raw)
		}
	})

	t.Run("UTF-8 BOM CRLF stays UTF-8 BOM CRLF", func(t *testing.T) {
		dir := t.TempDir()
		target := filepath.Join(dir, "bom.pas")
		initial := append([]byte{0xEF, 0xBB, 0xBF}, []byte("unit B;\r\nend.\r\n")...)
		if err := os.WriteFile(target, initial, 0644); err != nil {
			t.Fatal(err)
		}

		res, err := WriteTextFile(target, "unit B;\n// Produção\nend.\n", WriteOptions{})
		if err != nil {
			t.Fatalf("WriteTextFile failed: %v", err)
		}
		if res.Encoding != EncodingUTF8 || !res.HasBOM || res.EOL != EOLCRLF {
			t.Errorf("WriteResult = %+v", res)
		}
		raw, _ := os.ReadFile(target)
		if !HasBOM(raw) {
			t.Errorf("BOM was stripped")
		}
		if !bytes.Contains(raw, []byte("Produção\r\n")) {
			t.Errorf("expected UTF-8 CRLF bytes, got %q", string(raw))
		}
	})

	t.Run("preserves file permissions", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("POSIX permissions not applicable on Windows")
		}
		dir := t.TempDir()
		target := filepath.Join(dir, "secret.pas")
		if err := os.WriteFile(target, []byte("unit S;\r\n"), 0600); err != nil {
			t.Fatal(err)
		}

		if _, err := WriteTextFile(target, "unit S;\nend.\n", WriteOptions{}); err != nil {
			t.Fatalf("WriteTextFile failed: %v", err)
		}
		st, err := os.Stat(target)
		if err != nil {
			t.Fatal(err)
		}
		if st.Mode().Perm() != 0600 {
			t.Errorf("perm = %o, want 0600", st.Mode().Perm())
		}
	})
}

func TestWriteTextFileDryRunAndStrictError(t *testing.T) {
	dir := t.TempDir()
	dryTarget := filepath.Join(dir, "dry.pas")
	res, err := WriteTextFile(dryTarget, "unit Dry;\n// Ação\n", WriteOptions{DryRun: true})
	if err != nil {
		t.Fatalf("DryRun failed: %v", err)
	}
	if !res.DryRun || res.Encoding != EncodingCP1252 || res.Lines != 2 || res.Bytes == 0 {
		t.Errorf("DryRun result = %+v", res)
	}
	if _, statErr := os.Stat(dryTarget); !os.IsNotExist(statErr) {
		t.Errorf("DryRun created file on disk")
	}

	existing := filepath.Join(dir, "keep.pas")
	origBytes := []byte("unit Keep;\r\n// A\xe7\xe3o\r\n")
	if err := os.WriteFile(existing, origBytes, 0644); err != nil {
		t.Fatal(err)
	}

	_, err = WriteTextFile(existing, "unit Keep;\nteste → erro\n", WriteOptions{})
	var encErr *EncodeError
	if !errors.As(err, &encErr) {
		t.Fatalf("expected *EncodeError, got %v", err)
	}
	afterBytes, _ := os.ReadFile(existing)
	if !bytes.Equal(afterBytes, origBytes) {
		t.Errorf("file modified despite EncodeError")
	}
}

func TestEmptyFileDetectAndRead(t *testing.T) {
	dir := t.TempDir()
	empty := filepath.Join(dir, "empty.pas")
	if err := os.WriteFile(empty, nil, 0644); err != nil {
		t.Fatal(err)
	}

	decoded, info, _, err := ReadFileDecoded(empty)
	if err != nil {
		t.Fatalf("ReadFileDecoded(empty) failed: %v", err)
	}
	if decoded != "" || info.Lines != 0 || info.Encoding != EncodingCP1252 || info.EOL != EOLNone {
		t.Errorf("empty file = (%q, %+v)", decoded, info)
	}
}
