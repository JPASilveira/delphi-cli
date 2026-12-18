package delphi

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

// ReadRangeOptions controls line-range slicing and formatting in ReadRange.
type ReadRangeOptions struct {
	Start    int // 1-based inclusive; 0 defaults to 1
	End      int // 1-based inclusive; 0 means EOF
	Limit    int // mutually exclusive with End > 0
	Numbered bool
}

// ReadRangeResult holds decoded file content and metadata for a requested line range.
type ReadRangeResult struct {
	File       string   `json:"file"`
	Encoding   Encoding `json:"encoding"`
	HasBOM     bool     `json:"has_bom"`
	EOL        EOL      `json:"eol"`
	TotalLines int      `json:"total_lines"`
	StartLine  int      `json:"start_line"`
	EndLine    int      `json:"end_line"`
	Content    string   `json:"content"`
}

// ReplaceEdit defines a single exact-match replacement operation.
type ReplaceEdit struct {
	Old string `json:"old"`
	New string `json:"new"`
	All bool   `json:"all,omitempty"`
}

// ReplaceResult describes the outcome of Replace.
type ReplaceResult struct {
	File         string   `json:"file"`
	Encoding     Encoding `json:"encoding"`
	EOL          EOL      `json:"eol"`
	Replacements int      `json:"replacements"`
	LinesChanged []int    `json:"lines_changed"`
	DryRun       bool     `json:"dry_run"`
}

// EditLinesMode defines the operation performed by EditLines.
type EditLinesMode string

const (
	ModeReplace      EditLinesMode = "replace"
	ModeInsertBefore EditLinesMode = "insert-before"
	ModeInsertAfter  EditLinesMode = "insert-after"
	ModeDelete       EditLinesMode = "delete"
)

// EditLinesOptions configures a line-based file edit.
type EditLinesOptions struct {
	Start   int
	End     int
	Mode    EditLinesMode
	Content string
	DryRun  bool
}

// EditLinesResult describes the outcome of EditLines.
type EditLinesResult struct {
	File     string   `json:"file"`
	Encoding Encoding `json:"encoding"`
	EOL      EOL      `json:"eol"`
	OldLines int      `json:"old_lines"`
	NewLines int      `json:"new_lines"`
	DryRun   bool     `json:"dry_run"`
}

// ReadRange reads and decodes path, returning either the whole file or the requested 1-based line slice.
func ReadRange(path string, opts ReadRangeOptions) (ReadRangeResult, error) {
	if opts.End > 0 && opts.Limit > 0 {
		return ReadRangeResult{}, fmt.Errorf("cannot specify both --end and --limit")
	}
	if opts.Start < 0 || opts.End < 0 || opts.Limit < 0 {
		return ReadRangeResult{}, fmt.Errorf("line numbers and limit must be non-negative")
	}

	decoded, info, _, err := ReadFileDecoded(path)
	if err != nil {
		return ReadRangeResult{}, err
	}

	lines := SplitLines(decoded)
	total := len(lines)

	res := ReadRangeResult{
		File:       path,
		Encoding:   info.Encoding,
		HasBOM:     info.HasBOM,
		EOL:        info.EOL,
		TotalLines: total,
	}

	if total == 0 {
		if opts.Start > 1 {
			return ReadRangeResult{}, fmt.Errorf("start line %d out of range for empty file", opts.Start)
		}
		return res, nil
	}

	start := opts.Start
	if start == 0 {
		start = 1
	}
	if start > total {
		return ReadRangeResult{}, fmt.Errorf("start line %d out of range (file has %d lines)", start, total)
	}

	end := opts.End
	if opts.Limit > 0 {
		end = start + opts.Limit - 1
	}
	if end == 0 || end > total {
		end = total
	}
	if end < start {
		return ReadRangeResult{}, fmt.Errorf("end line %d is less than start line %d", end, start)
	}

	var sb strings.Builder
	for i := start; i <= end; i++ {
		if i > start {
			sb.WriteByte('\n')
		}
		if opts.Numbered {
			sb.WriteString(strconv.Itoa(i))
			sb.WriteString(": ")
		}
		sb.WriteString(lines[i-1].Text)
	}

	res.StartLine = start
	res.EndLine = end
	res.Content = sb.String()
	return res, nil
}

// buildNormalizedMap converts s to LF while tracking each normalized byte offset back to its
// original byte index in s (with a trailing sentinel len(s)).
func buildNormalizedMap(s string) (string, []int) {
	var sb strings.Builder
	sb.Grow(len(s))
	origIdx := make([]int, 0, len(s)+1)
	for i := 0; i < len(s); i++ {
		if s[i] == '\r' && i+1 < len(s) && s[i+1] == '\n' {
			origIdx = append(origIdx, i)
			sb.WriteByte('\n')
			i++
		} else {
			origIdx = append(origIdx, i)
			sb.WriteByte(s[i])
		}
	}
	origIdx = append(origIdx, len(s))
	return sb.String(), origIdx
}

func lineNumberAt(norm string, offset int) int {
	return strings.Count(norm[:offset], "\n") + 1
}

// Replace applies one or more exact substring edits sequentially in memory and writes the file
// atomically if all edits succeed and dryRun is false.
func Replace(path string, edits []ReplaceEdit, dryRun bool) (ReplaceResult, error) {
	if len(edits) == 0 {
		return ReplaceResult{}, fmt.Errorf("at least one edit is required")
	}

	rawBytes, err := os.ReadFile(path)
	if err != nil {
		return ReplaceResult{}, err
	}
	st, err := os.Stat(path)
	if err != nil {
		return ReplaceResult{}, err
	}
	perm := st.Mode().Perm()
	info := DetectInfo(rawBytes)
	domEOL := DominantEOL(rawBytes)

	decoded, err := DecodeBytes(rawBytes, info.Encoding)
	if err != nil {
		return ReplaceResult{}, err
	}

	current := decoded
	totalReplacements := 0
	var linesChanged []int

	for idx, edit := range edits {
		if edit.Old == "" {
			return ReplaceResult{}, fmt.Errorf("edit %d: old text cannot be empty", idx+1)
		}

		norm, origIdx := buildNormalizedMap(current)
		needle := NormalizeToLF(edit.Old)

		var matches []int
		searchFrom := 0
		for {
			pos := strings.Index(norm[searchFrom:], needle)
			if pos < 0 {
				break
			}
			absPos := searchFrom + pos
			matches = append(matches, absPos)
			searchFrom = absPos + len(needle)
		}

		if len(matches) == 0 {
			return ReplaceResult{}, fmt.Errorf("edit %d: text not found", idx+1)
		}
		if len(matches) > 1 && !edit.All {
			lineNums := make([]string, len(matches))
			for i, m := range matches {
				lineNums[i] = strconv.Itoa(lineNumberAt(norm, m))
			}
			return ReplaceResult{}, fmt.Errorf("edit %d: found %d matches (at lines %s); provide more context or pass --all", idx+1, len(matches), strings.Join(lineNums, ", "))
		}

		replacement := ApplyEOL(NormalizeToLF(edit.New), domEOL)

		var out strings.Builder
		out.Grow(len(current))
		cursor := 0
		for _, m := range matches {
			origStart := origIdx[m]
			origEnd := origIdx[m+len(needle)]
			out.WriteString(current[cursor:origStart])
			out.WriteString(replacement)
			cursor = origEnd
			totalReplacements++
			linesChanged = append(linesChanged, lineNumberAt(norm, m))
		}
		out.WriteString(current[cursor:])
		current = out.String()
	}

	encoded, err := EncodeString(current, info.Encoding, info.HasBOM)
	if err != nil {
		return ReplaceResult{}, err
	}

	if !dryRun {
		if err := WriteFileAtomic(path, encoded, perm); err != nil {
			return ReplaceResult{}, err
		}
	}

	reportedEOL := info.EOL
	if reportedEOL == EOLNone {
		reportedEOL = domEOL
	}

	return ReplaceResult{
		File:         path,
		Encoding:     info.Encoding,
		EOL:          reportedEOL,
		Replacements: totalReplacements,
		LinesChanged: linesChanged,
		DryRun:       dryRun,
	}, nil
}

func eolString(eol EOL) string {
	if eol == EOLLF {
		return "\n"
	}
	return "\r\n"
}

// EditLines replaces, inserts before/after, or deletes a 1-based line range while preserving
// encoding, BOM, permissions, and untouched lines' original EOLs.
func EditLines(path string, opts EditLinesOptions) (EditLinesResult, error) {
	mode := opts.Mode
	if mode == "" {
		mode = ModeReplace
	}
	switch mode {
	case ModeReplace, ModeInsertBefore, ModeInsertAfter, ModeDelete:
	default:
		return EditLinesResult{}, fmt.Errorf("unsupported mode: %q (supported: replace, insert-before, insert-after, delete)", mode)
	}

	rawBytes, err := os.ReadFile(path)
	if err != nil {
		return EditLinesResult{}, err
	}
	st, err := os.Stat(path)
	if err != nil {
		return EditLinesResult{}, err
	}
	perm := st.Mode().Perm()
	info := DetectInfo(rawBytes)
	domEOL := DominantEOL(rawBytes)
	domStr := eolString(domEOL)

	decoded, err := DecodeBytes(rawBytes, info.Encoding)
	if err != nil {
		return EditLinesResult{}, err
	}

	lines := SplitLines(decoded)
	oldTotal := len(lines)

	buildNewSegments := func(content string, omitLastEnding bool) []Line {
		if content == "" {
			return nil
		}
		norm := NormalizeToLF(content)
		segs := SplitLines(norm)
		for i := range segs {
			segs[i].Ending = domStr
		}
		if omitLastEnding && len(segs) > 0 && !strings.HasSuffix(norm, "\n") {
			segs[len(segs)-1].Ending = ""
		}
		return segs
	}

	var result []Line

	switch mode {
	case ModeReplace:
		end := opts.End
		if end == 0 {
			end = opts.Start
		}
		if opts.Start < 1 || end < opts.Start || end > oldTotal {
			return EditLinesResult{}, fmt.Errorf("invalid line range %d..%d for file with %d lines", opts.Start, end, oldTotal)
		}
		omitLast := end == oldTotal && lines[oldTotal-1].Ending == ""
		inserted := buildNewSegments(opts.Content, omitLast)
		result = make([]Line, 0, oldTotal-(end-opts.Start+1)+len(inserted))
		result = append(result, lines[:opts.Start-1]...)
		result = append(result, inserted...)
		result = append(result, lines[end:]...)
		if omitLast && len(inserted) == 0 && len(result) > 0 {
			result[len(result)-1].Ending = ""
		}

	case ModeDelete:
		end := opts.End
		if end == 0 {
			end = opts.Start
		}
		if opts.Start < 1 || end < opts.Start || end > oldTotal {
			return EditLinesResult{}, fmt.Errorf("invalid line range %d..%d for file with %d lines", opts.Start, end, oldTotal)
		}
		omitLast := end == oldTotal && lines[oldTotal-1].Ending == ""
		result = make([]Line, 0, oldTotal-(end-opts.Start+1))
		result = append(result, lines[:opts.Start-1]...)
		result = append(result, lines[end:]...)
		if omitLast && len(result) > 0 {
			result[len(result)-1].Ending = ""
		}

	case ModeInsertBefore:
		if oldTotal == 0 {
			if opts.Start != 0 && opts.Start != 1 {
				return EditLinesResult{}, fmt.Errorf("invalid start line %d for empty file (use 1)", opts.Start)
			}
			result = buildNewSegments(opts.Content, false)
		} else {
			if opts.Start < 1 || opts.Start > oldTotal {
				return EditLinesResult{}, fmt.Errorf("invalid start line %d for file with %d lines", opts.Start, oldTotal)
			}
			inserted := buildNewSegments(opts.Content, false)
			result = make([]Line, 0, oldTotal+len(inserted))
			result = append(result, lines[:opts.Start-1]...)
			result = append(result, inserted...)
			result = append(result, lines[opts.Start-1:]...)
		}

	case ModeInsertAfter:
		if oldTotal == 0 {
			if opts.Start != 0 && opts.Start != 1 {
				return EditLinesResult{}, fmt.Errorf("invalid start line %d for empty file (use 0 or 1)", opts.Start)
			}
			result = buildNewSegments(opts.Content, false)
		} else {
			if opts.Start < 0 || opts.Start > oldTotal {
				return EditLinesResult{}, fmt.Errorf("invalid start line %d for file with %d lines", opts.Start, oldTotal)
			}
			omitLast := false
			prefix := make([]Line, opts.Start)
			copy(prefix, lines[:opts.Start])
			if opts.Start == oldTotal && len(prefix) > 0 && prefix[len(prefix)-1].Ending == "" {
				omitLast = true
				if opts.Content != "" {
					prefix[len(prefix)-1].Ending = domStr
				}
			}
			inserted := buildNewSegments(opts.Content, omitLast)
			result = make([]Line, 0, oldTotal+len(inserted))
			result = append(result, prefix...)
			result = append(result, inserted...)
			result = append(result, lines[opts.Start:]...)
		}
	}

	var sb strings.Builder
	for _, seg := range result {
		sb.WriteString(seg.Text)
		sb.WriteString(seg.Ending)
	}
	finalText := sb.String()

	encoded, err := EncodeString(finalText, info.Encoding, info.HasBOM)
	if err != nil {
		return EditLinesResult{}, err
	}

	if !opts.DryRun {
		if err := WriteFileAtomic(path, encoded, perm); err != nil {
			return EditLinesResult{}, err
		}
	}

	reportedEOL := info.EOL
	if reportedEOL == EOLNone {
		reportedEOL = domEOL
	}

	return EditLinesResult{
		File:     path,
		Encoding: info.Encoding,
		EOL:      reportedEOL,
		OldLines: oldTotal,
		NewLines: len(result),
		DryRun:   opts.DryRun,
	}, nil
}
