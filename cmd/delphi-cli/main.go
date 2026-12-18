package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/jpasilveira/delphi-cli/pkg/delphi"
)

type errorResponse struct {
	Success bool   `json:"success"`
	File    string `json:"file,omitempty"`
	Error   string `json:"error"`
}

type detectResponse struct {
	Success bool `json:"success"`
	File    string `json:"file"`
	delphi.FileInfo
}

type readResponse struct {
	Success bool `json:"success"`
	delphi.ReadRangeResult
}

type searchResponse struct {
	Success bool `json:"success"`
	delphi.SearchResult
}

type replaceResponse struct {
	Success bool `json:"success"`
	delphi.ReplaceResult
}

type editLinesResponse struct {
	Success bool `json:"success"`
	delphi.EditLinesResult
}

type writeResponse struct {
	Success bool `json:"success"`
	delphi.WriteResult
}

func writeJSON(w io.Writer, v any) int {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		fmt.Fprintf(w, "{\"success\":false,\"error\":%q}\n", err.Error())
		return 1
	}
	fmt.Fprintln(w, string(data))
	return 0
}

func failJSON(w io.Writer, file string, errMsg string) int {
	writeJSON(w, errorResponse{
		Success: false,
		File:    file,
		Error:   errMsg,
	})
	return 1
}

func printUsage(w io.Writer) {
	fmt.Fprint(w, `Usage: delphi-cli <command> [arguments]

Commands:
  detect <file>
      Inspect encoding, BOM, line endings (CRLF/LF), line count, and byte size.

  read <file> [--start N] [--end M | --limit K] [--numbered] [--raw]
      Read full file or 1-based line range decoded to UTF-8.

  search <pattern> <path...> [--regex] [--ignore-case|-i] [--ext .pas,.dfm]
                             [--context N] [--max-matches N] [--raw]
      Search files or directories decoding Windows-1252/UTF-8 to UTF-8.

  replace <file> [--old <text> --new <text>] | [--old-file <p> --new-file <p>] | [--stdin-json]
                 [--all] [--dry-run]
      Exact text replacement preserving encoding, BOM, and line endings.
      With --stdin-json, accepts {"old":"...","new":"..."} or {"edits":[...]}.

  edit-lines <file> --start N [--end M] [--mode replace|insert-before|insert-after|delete]
                    [--content <text>] [--stdin] [--dry-run]
      Edit a 1-based line range preserving encoding, BOM, and line endings.

  write <file> [--encoding windows-1252|utf-8|utf-8-bom] [--eol crlf|lf]
               [--content <text>] [--dry-run]
      Write full file content (via --content, 2nd argument, or stdin).
      Defaults to windows-1252 + crlf for new files; preserves metadata for existing files.
`)
}

// Run executes the CLI with injectable arguments and I/O streams, returning the exit code.
func Run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		return failJSON(stdout, "", "missing command (run 'delphi-cli help' for usage)")
	}

	cmd := args[0]
	rest := args[1:]

	switch cmd {
	case "help", "-h", "--help":
		printUsage(stdout)
		return 0
	case "detect":
		return handleDetect(rest, stdout)
	case "read":
		return handleRead(rest, stdout)
	case "search":
		return handleSearch(rest, stdout)
	case "replace":
		return handleReplace(rest, stdin, stdout)
	case "edit-lines":
		return handleEditLines(rest, stdin, stdout)
	case "write":
		return handleWrite(rest, stdin, stdout)
	default:
		return failJSON(stdout, "", fmt.Sprintf("unknown command: %q (run 'delphi-cli help' for usage)", cmd))
	}
}

func newFlagSet(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	return fs
}

func parseFlags(fs *flag.FlagSet, args []string, boolFlags map[string]bool, stdout io.Writer) (helpShown bool, ok bool) {
	if err := fs.Parse(reorderArgs(args, boolFlags)); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			printUsage(stdout)
			return true, true
		}
		failJSON(stdout, "", err.Error())
		return false, false
	}
	return false, true
}

func handleDetect(args []string, stdout io.Writer) int {
	fs := newFlagSet("detect")
	if helpShown, ok := parseFlags(fs, args, nil, stdout); !ok {
		return 1
	} else if helpShown {
		return 0
	}
	if fs.NArg() != 1 {
		return failJSON(stdout, "", "usage: delphi-cli detect <file>")
	}
	filePath := fs.Arg(0)
	info, err := delphi.DetectFile(filePath)
	if err != nil {
		return failJSON(stdout, filePath, err.Error())
	}
	return writeJSON(stdout, detectResponse{
		Success:  true,
		File:     filePath,
		FileInfo: info,
	})
}

func handleRead(args []string, stdout io.Writer) int {
	fs := newFlagSet("read")
	start := fs.Int("start", 0, "start line (1-based)")
	end := fs.Int("end", 0, "end line (1-based, inclusive)")
	limit := fs.Int("limit", 0, "max number of lines to return")
	numbered := fs.Bool("numbered", false, "prefix each line with its line number")
	raw := fs.Bool("raw", false, "output raw UTF-8 text instead of JSON")

	boolFlags := map[string]bool{"numbered": true, "raw": true}
	if helpShown, ok := parseFlags(fs, args, boolFlags, stdout); !ok {
		return 1
	} else if helpShown {
		return 0
	}
	if fs.NArg() != 1 {
		return failJSON(stdout, "", "usage: delphi-cli read <file> [--start N] [--end M | --limit K] [--numbered] [--raw]")
	}

	filePath := fs.Arg(0)
	res, err := delphi.ReadRange(filePath, delphi.ReadRangeOptions{
		Start:    *start,
		End:      *end,
		Limit:    *limit,
		Numbered: *numbered,
	})
	if err != nil {
		return failJSON(stdout, filePath, err.Error())
	}
	if *raw {
		if res.Content != "" {
			fmt.Fprintln(stdout, res.Content)
		}
		return 0
	}
	return writeJSON(stdout, readResponse{
		Success:         true,
		ReadRangeResult: res,
	})
}

func handleSearch(args []string, stdout io.Writer) int {
	fs := newFlagSet("search")
	useRegex := fs.Bool("regex", false, "interpret pattern as regular expression")
	ignoreCase := fs.Bool("ignore-case", false, "case-insensitive search")
	ignoreCaseShort := fs.Bool("i", false, "case-insensitive search")
	ext := fs.String("ext", "", "comma-separated extensions filter for directory walks")
	contextLines := fs.Int("context", 0, "number of context lines before and after each match")
	maxMatches := fs.Int("max-matches", 200, "maximum matches to return (0 = unlimited)")
	raw := fs.Bool("raw", false, "output grep-style plain text instead of JSON")

	boolFlags := map[string]bool{"regex": true, "ignore-case": true, "i": true, "raw": true}
	if helpShown, ok := parseFlags(fs, args, boolFlags, stdout); !ok {
		return 1
	} else if helpShown {
		return 0
	}
	if fs.NArg() < 2 {
		return failJSON(stdout, "", "usage: delphi-cli search <pattern> <path...> [--regex] [--ignore-case|-i] [--ext .pas,.dfm] [--context N] [--max-matches N] [--raw]")
	}

	var exts []string
	if strings.TrimSpace(*ext) != "" {
		exts = strings.Split(*ext, ",")
	}

	res, err := delphi.Search(delphi.SearchOptions{
		Pattern:    fs.Arg(0),
		Paths:      fs.Args()[1:],
		Regex:      *useRegex,
		IgnoreCase: *ignoreCase || *ignoreCaseShort,
		Extensions: exts,
		Context:    *contextLines,
		MaxMatches: *maxMatches,
	})
	if err != nil {
		return failJSON(stdout, "", err.Error())
	}

	if *raw {
		hasContext := *contextLines > 0
		for i, m := range res.Matches {
			if hasContext && i > 0 {
				fmt.Fprintln(stdout, "--")
			}
			for j, b := range m.Before {
				fmt.Fprintf(stdout, "%s-%d-%s\n", m.File, m.Line-len(m.Before)+j, b)
			}
			fmt.Fprintf(stdout, "%s:%d:%s\n", m.File, m.Line, m.Text)
			for j, a := range m.After {
				fmt.Fprintf(stdout, "%s-%d-%s\n", m.File, m.Line+1+j, a)
			}
		}
		return 0
	}
	return writeJSON(stdout, searchResponse{
		Success:      true,
		SearchResult: res,
	})
}

type stdinReplaceEdit struct {
	Old *string `json:"old"`
	New *string `json:"new"`
	All bool    `json:"all"`
}

type stdinReplacePayload struct {
	Old   *string            `json:"old"`
	New   *string            `json:"new"`
	All   bool               `json:"all"`
	Edits []stdinReplaceEdit `json:"edits"`
}

func handleReplace(args []string, stdin io.Reader, stdout io.Writer) int {
	fs := newFlagSet("replace")
	oldText := fs.String("old", "", "exact text to find")
	newText := fs.String("new", "", "replacement text")
	oldFile := fs.String("old-file", "", "UTF-8 file containing exact text to find")
	newFile := fs.String("new-file", "", "UTF-8 file containing replacement text")
	stdinJSON := fs.Bool("stdin-json", false, "read replacement payload as JSON from stdin")
	all := fs.Bool("all", false, "replace all occurrences")
	dryRun := fs.Bool("dry-run", false, "validate without modifying the file")

	boolFlags := map[string]bool{"stdin-json": true, "all": true, "dry-run": true}
	if helpShown, ok := parseFlags(fs, args, boolFlags, stdout); !ok {
		return 1
	} else if helpShown {
		return 0
	}
	if fs.NArg() != 1 {
		return failJSON(stdout, "", "usage: delphi-cli replace <file> [--old <text> --new <text> | --old-file <p> --new-file <p> | --stdin-json] [--all] [--dry-run]")
	}
	filePath := fs.Arg(0)

	visited := make(map[string]bool)
	fs.Visit(func(f *flag.Flag) { visited[f.Name] = true })

	useInline := visited["old"] || visited["new"]
	useFiles := visited["old-file"] || visited["new-file"]
	useStdin := *stdinJSON

	modes := 0
	if useInline {
		modes++
	}
	if useFiles {
		modes++
	}
	if useStdin {
		modes++
	}
	if modes != 1 {
		return failJSON(stdout, filePath, "specify exactly one input mode: (--old and --new), (--old-file and --new-file), or --stdin-json")
	}

	var edits []delphi.ReplaceEdit
	switch {
	case useInline:
		if !visited["old"] || !visited["new"] {
			return failJSON(stdout, filePath, "both --old and --new are required")
		}
		edits = []delphi.ReplaceEdit{{Old: *oldText, New: *newText, All: *all}}

	case useFiles:
		if !visited["old-file"] || !visited["new-file"] {
			return failJSON(stdout, filePath, "both --old-file and --new-file are required")
		}
		ob, err := os.ReadFile(*oldFile)
		if err != nil {
			return failJSON(stdout, filePath, fmt.Sprintf("reading --old-file: %v", err))
		}
		nb, err := os.ReadFile(*newFile)
		if err != nil {
			return failJSON(stdout, filePath, fmt.Sprintf("reading --new-file: %v", err))
		}
		edits = []delphi.ReplaceEdit{{Old: string(ob), New: string(nb), All: *all}}

	case useStdin:
		raw, err := io.ReadAll(stdin)
		if err != nil {
			return failJSON(stdout, filePath, fmt.Sprintf("reading stdin: %v", err))
		}
		var payload stdinReplacePayload
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&payload); err != nil {
			return failJSON(stdout, filePath, fmt.Sprintf("invalid JSON on stdin: %v", err))
		}
		if err := dec.Decode(&struct{}{}); err != io.EOF {
			return failJSON(stdout, filePath, "invalid JSON on stdin: unexpected trailing data")
		}
		if payload.Edits != nil {
			if payload.Old != nil || payload.New != nil {
				return failJSON(stdout, filePath, "stdin JSON cannot combine 'edits' with top-level 'old'/'new'")
			}
			if len(payload.Edits) == 0 {
				return failJSON(stdout, filePath, "stdin JSON 'edits' array cannot be empty")
			}
			edits = make([]delphi.ReplaceEdit, 0, len(payload.Edits))
			for i, item := range payload.Edits {
				if item.Old == nil || item.New == nil {
					return failJSON(stdout, filePath, fmt.Sprintf("stdin JSON edit %d must contain both 'old' and 'new'", i+1))
				}
				edits = append(edits, delphi.ReplaceEdit{
					Old: *item.Old,
					New: *item.New,
					All: item.All || payload.All || *all,
				})
			}
		} else {
			if payload.Old == nil || payload.New == nil {
				return failJSON(stdout, filePath, "stdin JSON must contain both 'old' and 'new' (or an 'edits' array)")
			}
			edits = []delphi.ReplaceEdit{{Old: *payload.Old, New: *payload.New, All: payload.All || *all}}
		}
	}

	res, err := delphi.Replace(filePath, edits, *dryRun)
	if err != nil {
		return failJSON(stdout, filePath, err.Error())
	}
	return writeJSON(stdout, replaceResponse{
		Success:       true,
		ReplaceResult: res,
	})
}

func handleEditLines(args []string, stdin io.Reader, stdout io.Writer) int {
	fs := newFlagSet("edit-lines")
	start := fs.Int("start", 0, "start line (1-based)")
	end := fs.Int("end", 0, "end line (1-based, inclusive)")
	modeStr := fs.String("mode", string(delphi.ModeReplace), "replace, insert-before, insert-after, or delete")
	contentFlag := fs.String("content", "", "UTF-8 replacement/insertion text")
	useStdin := fs.Bool("stdin", false, "read content from stdin")
	dryRun := fs.Bool("dry-run", false, "validate without modifying the file")

	boolFlags := map[string]bool{"stdin": true, "dry-run": true}
	if helpShown, ok := parseFlags(fs, args, boolFlags, stdout); !ok {
		return 1
	} else if helpShown {
		return 0
	}
	if fs.NArg() != 1 {
		return failJSON(stdout, "", "usage: delphi-cli edit-lines <file> --start N [--end M] [--mode replace|insert-before|insert-after|delete] [--content <text>] [--stdin] [--dry-run]")
	}
	filePath := fs.Arg(0)

	visited := make(map[string]bool)
	fs.Visit(func(f *flag.Flag) { visited[f.Name] = true })

	if !visited["start"] {
		return failJSON(stdout, filePath, "--start is required")
	}

	mode := delphi.EditLinesMode(strings.ToLower(strings.TrimSpace(*modeStr)))
	switch mode {
	case delphi.ModeReplace, delphi.ModeInsertBefore, delphi.ModeInsertAfter, delphi.ModeDelete:
	default:
		return failJSON(stdout, filePath, fmt.Sprintf("unsupported mode: %q (supported: replace, insert-before, insert-after, delete)", mode))
	}

	var content string
	if mode != delphi.ModeDelete {
		if *useStdin && visited["content"] {
			return failJSON(stdout, filePath, "cannot specify both --content and --stdin")
		}
		if *useStdin || !visited["content"] {
			raw, err := io.ReadAll(stdin)
			if err != nil {
				return failJSON(stdout, filePath, fmt.Sprintf("reading stdin: %v", err))
			}
			content = string(raw)
		} else {
			content = *contentFlag
		}
	}

	res, err := delphi.EditLines(filePath, delphi.EditLinesOptions{
		Start:   *start,
		End:     *end,
		Mode:    mode,
		Content: content,
		DryRun:  *dryRun,
	})
	if err != nil {
		return failJSON(stdout, filePath, err.Error())
	}
	return writeJSON(stdout, editLinesResponse{
		Success:         true,
		EditLinesResult: res,
	})
}

func handleWrite(args []string, stdin io.Reader, stdout io.Writer) int {
	fs := newFlagSet("write")
	encFlag := fs.String("encoding", "", "target encoding (windows-1252, utf-8, utf-8-bom)")
	eolFlag := fs.String("eol", "", "target line endings (crlf, lf)")
	contentFlag := fs.String("content", "", "UTF-8 file content")
	dryRun := fs.Bool("dry-run", false, "validate without writing to disk")

	boolFlags := map[string]bool{"dry-run": true}
	if helpShown, ok := parseFlags(fs, args, boolFlags, stdout); !ok {
		return 1
	} else if helpShown {
		return 0
	}
	if fs.NArg() < 1 || fs.NArg() > 2 {
		return failJSON(stdout, "", "usage: delphi-cli write <file> [<content>] [--encoding <enc>] [--eol crlf|lf] [--content <text>] [--dry-run]")
	}
	filePath := fs.Arg(0)

	visited := make(map[string]bool)
	fs.Visit(func(f *flag.Flag) { visited[f.Name] = true })

	var opts delphi.WriteOptions
	opts.DryRun = *dryRun

	if visited["encoding"] {
		enc, bom, err := delphi.NormalizeEncoding(*encFlag)
		if err != nil {
			return failJSON(stdout, filePath, err.Error())
		}
		opts.Encoding = enc
		opts.HasBOM = &bom
	}
	if visited["eol"] {
		eol, err := delphi.NormalizeEOL(*eolFlag)
		if err != nil {
			return failJSON(stdout, filePath, err.Error())
		}
		opts.EOL = eol
	}

	var content string
	switch {
	case visited["content"] && fs.NArg() == 2:
		return failJSON(stdout, filePath, "cannot specify both --content and positional content argument")
	case visited["content"]:
		content = *contentFlag
	case fs.NArg() == 2:
		content = fs.Arg(1)
	default:
		raw, err := io.ReadAll(stdin)
		if err != nil {
			return failJSON(stdout, filePath, fmt.Sprintf("reading stdin: %v", err))
		}
		content = string(raw)
	}

	res, err := delphi.WriteTextFile(filePath, content, opts)
	if err != nil {
		return failJSON(stdout, filePath, err.Error())
	}
	return writeJSON(stdout, writeResponse{
		Success:     true,
		WriteResult: res,
	})
}

func main() {
	os.Exit(Run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
