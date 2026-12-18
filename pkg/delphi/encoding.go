package delphi

import (
	"bytes"
	"fmt"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"
)

// Encoding represents a supported file character encoding.
type Encoding string

const (
	EncodingCP1252  Encoding = "windows-1252"
	EncodingUTF8    Encoding = "utf-8"
	EncodingUTF8BOM Encoding = "utf-8-bom"
)

// EOL represents the line-ending style of a file.
type EOL string

const (
	EOLCRLF  EOL = "crlf"
	EOLLF    EOL = "lf"
	EOLMixed EOL = "mixed"
	EOLNone  EOL = "none"
)

var utf8BOM = []byte{0xEF, 0xBB, 0xBF}

// FileInfo describes the detected encoding, BOM, line endings, and size of a file.
type FileInfo struct {
	Encoding  Encoding `json:"encoding"`
	HasBOM    bool     `json:"has_bom"`
	ASCIIOnly bool     `json:"ascii_only"`
	EOL       EOL      `json:"eol"`
	Lines     int      `json:"lines"`
	Bytes     int      `json:"bytes"`
}

// Line represents a single line of text together with its original line ending.
type Line struct {
	Text   string
	Ending string
}

// EncodeError reports a rune that cannot be represented in Windows-1252.
type EncodeError struct {
	Rune   rune
	Line   int
	Column int
}

func (e *EncodeError) Error() string {
	return fmt.Sprintf("cannot encode character %q (U+%04X) in windows-1252 at line %d, column %d", e.Rune, e.Rune, e.Line, e.Column)
}

// NormalizeEncoding parses encoding names and aliases into a canonical Encoding and BOM flag.
func NormalizeEncoding(raw string) (Encoding, bool, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "windows-1252", "cp1252", "win-1252", "ansi":
		return EncodingCP1252, false, nil
	case "utf-8", "utf8":
		return EncodingUTF8, false, nil
	case "utf-8-bom", "utf8-bom":
		return EncodingUTF8, true, nil
	default:
		return "", false, fmt.Errorf("unsupported encoding: %q (supported: windows-1252, utf-8, utf-8-bom)", raw)
	}
}

// NormalizeEOL parses a line-ending name ("crlf" or "lf").
func NormalizeEOL(raw string) (EOL, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "crlf":
		return EOLCRLF, nil
	case "lf":
		return EOLLF, nil
	default:
		return "", fmt.Errorf("unsupported eol: %q (supported: crlf, lf)", raw)
	}
}

// HasBOM reports whether data starts with a UTF-8 BOM.
func HasBOM(data []byte) bool {
	return bytes.HasPrefix(data, utf8BOM)
}

// RemoveBOM removes a leading UTF-8 BOM if present.
func RemoveBOM(data []byte) []byte {
	if HasBOM(data) {
		return data[len(utf8BOM):]
	}
	return data
}

func countEOLs(data []byte) (crlf int, lf int) {
	for i := 0; i < len(data); i++ {
		if data[i] == '\n' {
			if i > 0 && data[i-1] == '\r' {
				crlf++
			} else {
				lf++
			}
		}
	}
	return crlf, lf
}

func countLinesBytes(data []byte) int {
	if len(data) == 0 {
		return 0
	}
	lines := bytes.Count(data, []byte{'\n'})
	if data[len(data)-1] != '\n' {
		lines++
	}
	return lines
}

// DominantEOL returns EOLCRLF when CRLF count >= LF count (including files with no newlines),
// and EOLLF otherwise.
func DominantEOL(data []byte) EOL {
	crlf, lf := countEOLs(data)
	if lf > crlf {
		return EOLLF
	}
	return EOLCRLF
}

// DetectInfo analyzes raw file bytes and returns deterministic encoding, BOM, EOL, and line stats.
func DetectInfo(data []byte) FileInfo {
	info := FileInfo{
		Bytes: len(data),
	}

	body := data
	if HasBOM(data) {
		info.Encoding = EncodingUTF8
		info.HasBOM = true
		info.ASCIIOnly = false
		body = data[len(utf8BOM):]
	} else {
		asciiOnly := true
		for _, b := range data {
			if b >= 0x80 {
				asciiOnly = false
				break
			}
		}
		info.ASCIIOnly = asciiOnly
		if asciiOnly {
			info.Encoding = EncodingCP1252
		} else if utf8.Valid(data) {
			info.Encoding = EncodingUTF8
		} else {
			info.Encoding = EncodingCP1252
		}
	}

	crlf, lf := countEOLs(body)
	switch {
	case crlf == 0 && lf == 0:
		info.EOL = EOLNone
	case crlf > 0 && lf == 0:
		info.EOL = EOLCRLF
	case lf > 0 && crlf == 0:
		info.EOL = EOLLF
	default:
		info.EOL = EOLMixed
	}

	info.Lines = countLinesBytes(body)
	return info
}

// DetectEncoding returns the detected encoding name for raw file bytes.
func DetectEncoding(data []byte) string {
	return string(DetectInfo(data).Encoding)
}

// SplitLines splits s into Line segments preserving each line's exact line ending.
// An empty string returns an empty slice.
func SplitLines(s string) []Line {
	if s == "" {
		return nil
	}
	var lines []Line
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			if i > start && s[i-1] == '\r' {
				lines = append(lines, Line{Text: s[start : i-1], Ending: "\r\n"})
			} else {
				lines = append(lines, Line{Text: s[start:i], Ending: "\n"})
			}
			start = i + 1
		}
	}
	if start < len(s) {
		lines = append(lines, Line{Text: s[start:], Ending: ""})
	}
	return lines
}

// CountLines returns the number of lines in s (0 for empty string).
func CountLines(s string) int {
	if s == "" {
		return 0
	}
	n := strings.Count(s, "\n")
	if s[len(s)-1] != '\n' {
		n++
	}
	return n
}

// NormalizeToLF converts all CRLF sequences in s to LF.
func NormalizeToLF(s string) string {
	return strings.ReplaceAll(s, "\r\n", "\n")
}

// ApplyEOL normalizes s to LF and then converts LF to the requested EOL style.
func ApplyEOL(s string, eol EOL) string {
	norm := NormalizeToLF(s)
	if eol == EOLCRLF {
		return strings.ReplaceAll(norm, "\n", "\r\n")
	}
	return norm
}

// DecodeBytes decodes raw bytes from enc to a UTF-8 Go string.
func DecodeBytes(data []byte, enc Encoding) (string, error) {
	switch enc {
	case EncodingUTF8, EncodingUTF8BOM:
		return string(RemoveBOM(data)), nil
	case EncodingCP1252:
		decoder := charmap.Windows1252.NewDecoder()
		decoded, err := decoder.Bytes(data)
		if err != nil {
			return "", err
		}
		return string(decoded), nil
	default:
		return "", fmt.Errorf("unsupported encoding: %s", enc)
	}
}

// EncodeString encodes a UTF-8 string into enc. For EncodingCP1252, every rune is validated
// strictly and any unencodable rune (including U+FFFD) returns *EncodeError.
func EncodeString(content string, enc Encoding, withBOM bool) ([]byte, error) {
	switch enc {
	case EncodingUTF8BOM:
		withBOM = true
		fallthrough
	case EncodingUTF8:
		if !withBOM {
			return []byte(content), nil
		}
		out := make([]byte, len(utf8BOM)+len(content))
		copy(out, utf8BOM)
		copy(out[len(utf8BOM):], content)
		return out, nil
	case EncodingCP1252:
		out := make([]byte, 0, len(content))
		line := 1
		col := 1
		for _, r := range content {
			if r == utf8.RuneError {
				return nil, &EncodeError{Rune: r, Line: line, Column: col}
			}
			b, ok := charmap.Windows1252.EncodeRune(r)
			if !ok {
				return nil, &EncodeError{Rune: r, Line: line, Column: col}
			}
			out = append(out, b)
			if r == '\n' {
				line++
				col = 1
			} else if r != '\r' {
				col++
			}
		}
		return out, nil
	default:
		return nil, fmt.Errorf("unsupported encoding: %s", enc)
	}
}
