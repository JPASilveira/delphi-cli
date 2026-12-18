package delphi

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

func TestDetectInfo(t *testing.T) {
	tests := []struct {
		name      string
		data      []byte
		wantEnc   Encoding
		wantBOM   bool
		wantASCII bool
		wantEOL   EOL
		wantDom   EOL
		wantLines int
	}{
		{
			name:      "utf8 with BOM",
			data:      append([]byte{0xEF, 0xBB, 0xBF}, []byte("Ação\r\n")...),
			wantEnc:   EncodingUTF8,
			wantBOM:   true,
			wantASCII: false,
			wantEOL:   EOLCRLF,
			wantDom:   EOLCRLF,
			wantLines: 1,
		},
		{
			name:      "pure ASCII defaults to windows-1252",
			data:      []byte("unit U;\r\nbegin\r\nend.\r\n"),
			wantEnc:   EncodingCP1252,
			wantBOM:   false,
			wantASCII: true,
			wantEOL:   EOLCRLF,
			wantDom:   EOLCRLF,
			wantLines: 3,
		},
		{
			name:      "empty file",
			data:      []byte{},
			wantEnc:   EncodingCP1252,
			wantBOM:   false,
			wantASCII: true,
			wantEOL:   EOLNone,
			wantDom:   EOLCRLF,
			wantLines: 0,
		},
		{
			name:      "valid multibyte utf8 without BOM",
			data:      []byte("Produção\n"),
			wantEnc:   EncodingUTF8,
			wantBOM:   false,
			wantASCII: false,
			wantEOL:   EOLLF,
			wantDom:   EOLLF,
			wantLines: 1,
		},
		{
			name:      "cp1252 accented bytes",
			data:      []byte("Produ\xe7\xe3o\r\n"),
			wantEnc:   EncodingCP1252,
			wantBOM:   false,
			wantASCII: false,
			wantEOL:   EOLCRLF,
			wantDom:   EOLCRLF,
			wantLines: 1,
		},
		{
			name:      "mixed EOL dominant crlf",
			data:      []byte("a\r\nb\nc\r\n"),
			wantEnc:   EncodingCP1252,
			wantBOM:   false,
			wantASCII: true,
			wantEOL:   EOLMixed,
			wantDom:   EOLCRLF,
			wantLines: 3,
		},
		{
			name:      "mixed EOL dominant lf",
			data:      []byte("a\nb\nc\r\n"),
			wantEnc:   EncodingCP1252,
			wantBOM:   false,
			wantASCII: true,
			wantEOL:   EOLMixed,
			wantDom:   EOLLF,
			wantLines: 3,
		},
		{
			name:      "undefined cp1252 byte 0x81",
			data:      []byte{'a', 0x81, 'b'},
			wantEnc:   EncodingCP1252,
			wantBOM:   false,
			wantASCII: false,
			wantEOL:   EOLNone,
			wantDom:   EOLCRLF,
			wantLines: 1,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := DetectInfo(tc.data)
			if got.Encoding != tc.wantEnc {
				t.Errorf("Encoding = %q, want %q", got.Encoding, tc.wantEnc)
			}
			if got.HasBOM != tc.wantBOM {
				t.Errorf("HasBOM = %v, want %v", got.HasBOM, tc.wantBOM)
			}
			if got.ASCIIOnly != tc.wantASCII {
				t.Errorf("ASCIIOnly = %v, want %v", got.ASCIIOnly, tc.wantASCII)
			}
			if got.EOL != tc.wantEOL {
				t.Errorf("EOL = %q, want %q", got.EOL, tc.wantEOL)
			}
			if got.Lines != tc.wantLines {
				t.Errorf("Lines = %d, want %d", got.Lines, tc.wantLines)
			}
			if got.Bytes != len(tc.data) {
				t.Errorf("Bytes = %d, want %d", got.Bytes, len(tc.data))
			}
			if dom := DominantEOL(tc.data); dom != tc.wantDom {
				t.Errorf("DominantEOL = %q, want %q", dom, tc.wantDom)
			}
		})
	}
}

func TestNormalizeEncodingAndEOL(t *testing.T) {
	encTests := []struct {
		raw     string
		wantEnc Encoding
		wantBOM bool
		wantErr bool
	}{
		{"windows-1252", EncodingCP1252, false, false},
		{"CP1252", EncodingCP1252, false, false},
		{" win-1252 ", EncodingCP1252, false, false},
		{"ansi", EncodingCP1252, false, false},
		{"utf-8", EncodingUTF8, false, false},
		{"UTF8", EncodingUTF8, false, false},
		{"utf-8-bom", EncodingUTF8, true, false},
		{"utf8-bom", EncodingUTF8, true, false},
		{"latin9", "", false, true},
	}

	for _, tc := range encTests {
		enc, bom, err := NormalizeEncoding(tc.raw)
		if tc.wantErr {
			if err == nil {
				t.Errorf("NormalizeEncoding(%q) expected error, got nil", tc.raw)
			}
			continue
		}
		if err != nil {
			t.Errorf("NormalizeEncoding(%q) unexpected error: %v", tc.raw, err)
		}
		if enc != tc.wantEnc || bom != tc.wantBOM {
			t.Errorf("NormalizeEncoding(%q) = (%q, %v), want (%q, %v)", tc.raw, enc, bom, tc.wantEnc, tc.wantBOM)
		}
	}

	eolTests := []struct {
		raw     string
		want    EOL
		wantErr bool
	}{
		{"crlf", EOLCRLF, false},
		{"CRLF", EOLCRLF, false},
		{" lf ", EOLLF, false},
		{"cr", "", true},
	}

	for _, tc := range eolTests {
		eol, err := NormalizeEOL(tc.raw)
		if tc.wantErr {
			if err == nil {
				t.Errorf("NormalizeEOL(%q) expected error, got nil", tc.raw)
			}
			continue
		}
		if err != nil {
			t.Errorf("NormalizeEOL(%q) unexpected error: %v", tc.raw, err)
		}
		if eol != tc.want {
			t.Errorf("NormalizeEOL(%q) = %q, want %q", tc.raw, eol, tc.want)
		}
	}
}

func TestEncodeStringStrictCP1252(t *testing.T) {
	t.Run("roundtrip portuguese and cp1252 specials", func(t *testing.T) {
		input := "Produção Automática — R$ 10,00 € Nº 1ª\r\n"
		encoded, err := EncodeString(input, EncodingCP1252, false)
		if err != nil {
			t.Fatalf("EncodeString failed: %v", err)
		}
		decoded, err := DecodeBytes(encoded, EncodingCP1252)
		if err != nil {
			t.Fatalf("DecodeBytes failed: %v", err)
		}
		if decoded != input {
			t.Errorf("roundtrip mismatch: got %q, want %q", decoded, input)
		}
	})

	t.Run("rejects unencodable rune with line and column", func(t *testing.T) {
		input := "linha 1\nseta → aqui"
		_, err := EncodeString(input, EncodingCP1252, false)
		if err == nil {
			t.Fatal("expected EncodeError, got nil")
		}
		var encErr *EncodeError
		if !errors.As(err, &encErr) {
			t.Fatalf("expected *EncodeError, got %T (%v)", err, err)
		}
		if encErr.Rune != '→' || encErr.Line != 2 || encErr.Column != 6 {
			t.Errorf("EncodeError = %+v, want Rune='→', Line=2, Column=6", encErr)
		}
		msg := encErr.Error()
		for _, want := range []string{"U+2192", "line 2", "column 6"} {
			if !strings.Contains(msg, want) {
				t.Errorf("Error() = %q, missing %q", msg, want)
			}
		}
	})

	t.Run("rejects all five undefined cp1252 bytes via U+FFFD", func(t *testing.T) {
		for _, bad := range []byte{0x81, 0x8D, 0x8F, 0x90, 0x9D} {
			raw := []byte{'a', bad, 'b'}
			info := DetectInfo(raw)
			if info.Encoding != EncodingCP1252 || info.ASCIIOnly {
				t.Errorf("byte 0x%X: DetectInfo = %+v, want CP1252 non-ASCII", bad, info)
			}
			decoded, err := DecodeBytes(raw, EncodingCP1252)
			if err != nil {
				t.Fatalf("byte 0x%X: DecodeBytes failed: %v", bad, err)
			}
			_, err = EncodeString(decoded, EncodingCP1252, false)
			if err == nil {
				t.Fatalf("byte 0x%X: expected EncodeError for U+FFFD, got nil", bad)
			}
			var encErr *EncodeError
			if !errors.As(err, &encErr) {
				t.Fatalf("byte 0x%X: expected *EncodeError, got %T (%v)", bad, err, err)
			}
			if encErr.Rune != '\uFFFD' || encErr.Line != 1 || encErr.Column != 2 {
				t.Errorf("byte 0x%X: EncodeError = %+v, want Rune=U+FFFD, Line=1, Column=2", bad, encErr)
			}
		}
	})

	t.Run("utf8 with and without BOM", func(t *testing.T) {
		withBOM, err := EncodeString("Ação", EncodingUTF8, true)
		if err != nil {
			t.Fatalf("EncodeString utf8+BOM failed: %v", err)
		}
		if !bytes.HasPrefix(withBOM, []byte{0xEF, 0xBB, 0xBF}) {
			t.Errorf("expected UTF-8 BOM prefix, got %x", withBOM)
		}
		withoutBOM, err := EncodeString("Ação", EncodingUTF8, false)
		if err != nil {
			t.Fatalf("EncodeString utf8 failed: %v", err)
		}
		if bytes.HasPrefix(withoutBOM, []byte{0xEF, 0xBB, 0xBF}) {
			t.Errorf("unexpected UTF-8 BOM prefix")
		}
	})
}

func TestSplitLinesAndCountLines(t *testing.T) {
	if got := SplitLines(""); len(got) != 0 {
		t.Errorf("SplitLines(\"\") len = %d, want 0", len(got))
	}
	if got := CountLines(""); got != 0 {
		t.Errorf("CountLines(\"\") = %d, want 0", got)
	}

	got := SplitLines("a\r\nb\r\n")
	if len(got) != 2 || got[0] != (Line{"a", "\r\n"}) || got[1] != (Line{"b", "\r\n"}) {
		t.Errorf("SplitLines(crlf) = %#v", got)
	}

	gotNoTrail := SplitLines("a\r\nb")
	if len(gotNoTrail) != 2 || gotNoTrail[0] != (Line{"a", "\r\n"}) || gotNoTrail[1] != (Line{"b", ""}) {
		t.Errorf("SplitLines(no trailing) = %#v", gotNoTrail)
	}

	gotBlank := SplitLines("a\n\n")
	if len(gotBlank) != 2 || gotBlank[0] != (Line{"a", "\n"}) || gotBlank[1] != (Line{"", "\n"}) {
		t.Errorf("SplitLines(blank) = %#v", gotBlank)
	}
}
