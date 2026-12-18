package delphi

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// SearchOptions configures a CP1252/UTF-8 aware text or regex search.
type SearchOptions struct {
	Pattern    string
	Paths      []string
	Regex      bool
	IgnoreCase bool
	Extensions []string // lowercase extensions with leading dot, e.g. ".pas"
	Context    int
	MaxMatches int // 0 = unlimited
}

// SearchMatch represents a single matching line with optional surrounding context.
type SearchMatch struct {
	File     string   `json:"file"`
	Encoding Encoding `json:"encoding"`
	Line     int      `json:"line"`
	Text     string   `json:"text"`
	Before   []string `json:"before,omitempty"`
	After    []string `json:"after,omitempty"`
}

// SearchResult aggregates matches across all searched files.
type SearchResult struct {
	Pattern      string        `json:"pattern"`
	TotalMatches int           `json:"total_matches"`
	Truncated    bool          `json:"truncated"`
	Matches      []SearchMatch `json:"matches"`
}

var skippedDirs = map[string]bool{
	".git":         true,
	"node_modules": true,
}

func isBinaryData(data []byte) bool {
	limit := len(data)
	if limit > 8192 {
		limit = 8192
	}
	return bytes.IndexByte(data[:limit], 0x00) >= 0
}

func normalizeExtensions(exts []string) map[string]bool {
	if len(exts) == 0 {
		return nil
	}
	m := make(map[string]bool, len(exts))
	for _, e := range exts {
		e = strings.ToLower(strings.TrimSpace(e))
		if e == "" {
			continue
		}
		if !strings.HasPrefix(e, ".") {
			e = "." + e
		}
		m[e] = true
	}
	if len(m) == 0 {
		return nil
	}
	return m
}

// Search searches files or directories decoding each file from its detected encoding to UTF-8.
func Search(opts SearchOptions) (SearchResult, error) {
	if opts.Pattern == "" {
		return SearchResult{}, fmt.Errorf("search pattern cannot be empty")
	}
	if len(opts.Paths) == 0 {
		return SearchResult{}, fmt.Errorf("at least one file or directory path is required")
	}
	if opts.Context < 0 {
		return SearchResult{}, fmt.Errorf("context must be non-negative")
	}
	if opts.MaxMatches < 0 {
		return SearchResult{}, fmt.Errorf("max-matches must be non-negative")
	}

	var matcher func(string) bool
	if opts.Regex {
		pat := opts.Pattern
		if opts.IgnoreCase {
			pat = "(?i)" + pat
		}
		re, err := regexp.Compile(pat)
		if err != nil {
			return SearchResult{}, fmt.Errorf("invalid regex %q: %w", opts.Pattern, err)
		}
		matcher = re.MatchString
	} else if opts.IgnoreCase {
		lowerPat := strings.ToLower(opts.Pattern)
		matcher = func(line string) bool {
			return strings.Contains(strings.ToLower(line), lowerPat)
		}
	} else {
		pat := opts.Pattern
		matcher = func(line string) bool {
			return strings.Contains(line, pat)
		}
	}

	extFilter := normalizeExtensions(opts.Extensions)
	seen := make(map[string]bool)
	var files []string

	for _, root := range opts.Paths {
		st, err := os.Stat(root)
		if err != nil {
			return SearchResult{}, err
		}
		if !st.IsDir() {
			clean := filepath.Clean(root)
			if !seen[clean] {
				seen[clean] = true
				files = append(files, root)
			}
			continue
		}

		err = filepath.WalkDir(root, func(p string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if d.IsDir() {
				if p != root && skippedDirs[d.Name()] {
					return filepath.SkipDir
				}
				return nil
			}
			if !d.Type().IsRegular() {
				return nil
			}
			if extFilter != nil {
				if !extFilter[strings.ToLower(filepath.Ext(d.Name()))] {
					return nil
				}
			}
			clean := filepath.Clean(p)
			if !seen[clean] {
				seen[clean] = true
				files = append(files, p)
			}
			return nil
		})
		if err != nil {
			return SearchResult{}, err
		}
	}

	res := SearchResult{
		Pattern: opts.Pattern,
		Matches: make([]SearchMatch, 0),
	}

	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			return SearchResult{}, err
		}
		if len(data) == 0 || isBinaryData(data) {
			continue
		}
		info := DetectInfo(data)
		decoded, err := DecodeBytes(data, info.Encoding)
		if err != nil {
			return SearchResult{}, err
		}
		lines := SplitLines(decoded)
		for idx, line := range lines {
			if !matcher(line.Text) {
				continue
			}
			if opts.MaxMatches > 0 && len(res.Matches) >= opts.MaxMatches {
				res.Truncated = true
				res.TotalMatches = len(res.Matches)
				return res, nil
			}
			m := SearchMatch{
				File:     f,
				Encoding: info.Encoding,
				Line:     idx + 1,
				Text:     line.Text,
			}
			if opts.Context > 0 {
				bStart := idx - opts.Context
				if bStart < 0 {
					bStart = 0
				}
				if bStart < idx {
					m.Before = make([]string, 0, idx-bStart)
					for j := bStart; j < idx; j++ {
						m.Before = append(m.Before, lines[j].Text)
					}
				}
				aEnd := idx + opts.Context
				if aEnd >= len(lines) {
					aEnd = len(lines) - 1
				}
				if aEnd > idx {
					m.After = make([]string, 0, aEnd-idx)
					for j := idx + 1; j <= aEnd; j++ {
						m.After = append(m.After, lines[j].Text)
					}
				}
			}
			res.Matches = append(res.Matches, m)
		}
	}

	res.TotalMatches = len(res.Matches)
	return res, nil
}
