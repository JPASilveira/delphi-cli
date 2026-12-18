package delphi

import (
	"errors"
	"os"
	"path/filepath"
)

// WriteOptions controls how WriteTextFile chooses encoding, BOM, EOL, and dry-run behavior.
type WriteOptions struct {
	Encoding Encoding // empty preserves existing file encoding or defaults to EncodingCP1252
	HasBOM   *bool    // nil preserves existing file BOM or defaults to false
	EOL      EOL      // empty preserves existing file EOL or defaults to EOLCRLF
	DryRun   bool
}

// WriteResult describes the outcome of WriteTextFile.
type WriteResult struct {
	File     string   `json:"file"`
	Encoding Encoding `json:"encoding"`
	HasBOM   bool     `json:"has_bom"`
	EOL      EOL      `json:"eol"`
	Lines    int      `json:"lines"`
	Bytes    int      `json:"bytes"`
	DryRun   bool     `json:"dry_run"`
}

// DetectFile reads path and returns its FileInfo metadata.
func DetectFile(path string) (FileInfo, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return FileInfo{}, err
	}
	return DetectInfo(data), nil
}

// ReadFileDecoded reads path, detects its encoding and metadata, and returns the decoded UTF-8
// text (preserving original \r\n / \n line endings), FileInfo, and file permissions.
func ReadFileDecoded(path string) (string, FileInfo, os.FileMode, error) {
	st, err := os.Stat(path)
	if err != nil {
		return "", FileInfo{}, 0, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", FileInfo{}, 0, err
	}
	info := DetectInfo(data)
	decoded, err := DecodeBytes(data, info.Encoding)
	if err != nil {
		return "", FileInfo{}, 0, err
	}
	return decoded, info, st.Mode().Perm(), nil
}

// WriteFileAtomic writes data to path atomically via a temporary file in the same directory.
func WriteFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".delphi-cli-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpPath, perm); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}

// WriteTextFile writes UTF-8 content to path using target encoding, BOM, and EOL rules.
func WriteTextFile(path string, content string, opts WriteOptions) (WriteResult, error) {
	targetEnc := EncodingCP1252
	targetBOM := false
	targetEOL := EOLCRLF
	perm := os.FileMode(0644)

	st, statErr := os.Stat(path)
	if statErr == nil {
		perm = st.Mode().Perm()
		raw, err := os.ReadFile(path)
		if err != nil {
			return WriteResult{}, err
		}
		info := DetectInfo(raw)
		targetEnc = info.Encoding
		targetBOM = info.HasBOM
		if info.EOL == EOLCRLF || info.EOL == EOLLF {
			targetEOL = info.EOL
		} else {
			targetEOL = DominantEOL(raw)
		}
	} else if !errors.Is(statErr, os.ErrNotExist) {
		return WriteResult{}, statErr
	}

	if opts.Encoding != "" {
		targetEnc = opts.Encoding
		if opts.Encoding == EncodingUTF8BOM {
			targetEnc = EncodingUTF8
			targetBOM = true
		} else if opts.HasBOM == nil {
			targetBOM = false
		}
	}
	if opts.HasBOM != nil {
		targetBOM = *opts.HasBOM
	}
	if targetEnc != EncodingUTF8 {
		targetBOM = false
	}
	if opts.EOL != "" {
		targetEOL = opts.EOL
	}

	formatted := ApplyEOL(content, targetEOL)
	encoded, err := EncodeString(formatted, targetEnc, targetBOM)
	if err != nil {
		return WriteResult{}, err
	}

	if !opts.DryRun {
		if err := WriteFileAtomic(path, encoded, perm); err != nil {
			return WriteResult{}, err
		}
	}

	return WriteResult{
		File:     path,
		Encoding: targetEnc,
		HasBOM:   targetBOM,
		EOL:      targetEOL,
		Lines:    CountLines(formatted),
		Bytes:    len(encoded),
		DryRun:   opts.DryRun,
	}, nil
}
