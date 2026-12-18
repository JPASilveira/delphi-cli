---
name: delphi-cli
description: Use when reading, searching, inspecting, or modifying Delphi source or form files (.pas, .dfm, .dpr, .dpk, .inc), especially in Delphi 7 or Windows-1252 / ANSI projects where UTF-8 tools risk corrupting accented characters, cedilla, BOM, or CRLF line endings.
---

# Safe Delphi File Operations with `delphi-cli`

## Overview

Delphi 7 projects store source files in **Windows-1252 (CP1252)** with **CRLF (`\r\n`)** line endings, while AI agents and standard file tools assume UTF-8. Using built-in tools silently corrupts accents and `ç`, misses CP1252 strings in search, and breaks line endings.

**Core principle:** Every read, search, and edit on a Delphi file goes through `delphi-cli`, and every existing Delphi file gets a bit-identical backup BEFORE any modification.

**Violating the letter of the rules is violating the spirit of the rules.**

## The Two Iron Rules

1. **NEVER use built-in file tools on Delphi files (`.pas`, `.dfm`, `.dpr`, `.dpk`, `.inc`).**
   Do not use `read_file`, `edit_file`, `write_file`, `grep`, `ripgrep`, `sed`, or UTF-8 scripts on them. Always use `delphi-cli` via shell commands. If `delphi-cli` is missing from `PATH`, stop and report it rather than falling back to UTF-8 tools.
2. **ALWAYS create a raw-byte backup BEFORE modifying any existing Delphi file.**
   Before running `delphi-cli replace`, `edit-lines`, or `write` on an existing file, copy its raw bytes to `<file>.backup` (or `<file>.YYYYMMDD-HHMMSS.backup` if `<file>.backup` already exists — **never overwrite an existing backup**). Verify the backup exists and matches byte size before editing.

**No exceptions:**
- Not because the project uses Git (`git` does not replace the mandatory on-disk backup; uncommitted edits may exist).
- Not because `delphi-cli` uses atomic writes or `--dry-run`.
- Not because the change is a "1-line tweak", "hotfix", or "urgent".
- Not because the file currently looks pure ASCII (Delphi 7 ASCII files are still Windows-1252).
- Not because the user casually says "use whatever tool is fastest".

## Required Workflow

Follow these four steps in order for every Delphi file task:

1. **Inspect & Locate** — Check metadata (`detect`), find lines (`search`), and read only needed slices (`read --start N --end M --numbered`).
2. **Backup First (Mandatory for any edit)** — Make a raw byte copy before the first edit to each file:
   ```bash
   # Linux / macOS
   SRC="src/UExemplo.pas"
   BAK="${SRC}.backup"
   [ -e "$BAK" ] && BAK="${SRC}.$(date +%Y%m%d-%H%M%S).backup"
   cp -p "$SRC" "$BAK" && ls -l "$SRC" "$BAK"
   ```
   ```powershell
   # Windows PowerShell
   $src = "src\UExemplo.pas"
   $bak = "$src.backup"
   if (Test-Path $bak) { $bak = "$src.$(Get-Date -Format 'yyyyMMdd-HHmmss').backup" }
   Copy-Item -LiteralPath $src -Destination $bak
   Get-Item $src, $bak | Select-Object Name, Length
   ```
3. **Edit via `delphi-cli`** — Prefer `replace --stdin-json` (avoids Pascal single-quote and Windows shell escaping bugs; supports single `{"old","new"}` or atomic batch `{"edits":[{"old","new"},...]}`). Use `edit-lines` for line ranges and `write` for new/full files.
   ```bash
   cat <<'EOF' | delphi-cli replace src/UExemplo.pas --stdin-json
   {
     "old": "LblStatus.Caption := 'Gerando Produção Automática...';",
     "new": "LblStatus.Caption := 'Gerando Produção & Expedição Automática...';"
   }
   EOF
   ```
4. **Verify** — Run `delphi-cli detect <file>` (confirm `windows-1252` and `crlf` preserved) and `delphi-cli read <file> --start <L-2> --end <L+2> --numbered` (confirm accents decoded cleanly). Leave `.backup` files intact unless the user explicitly asks to remove them, and never `git add` them.

## Quick Reference

Run `delphi-cli --help` for full flags. All commands return JSON with `"success": true|false`.

| Task | Command |
|------|---------|
| Inspect encoding/EOL/lines | `delphi-cli detect <file>` |
| Read line slice | `delphi-cli read <file> --start 1 --end 80 --numbered` |
| Search CP1252/UTF-8 text | `delphi-cli search "Produção" src/ --ext .pas,.dpr,.inc -i` |
| Exact edit / atomic batch | `delphi-cli replace <file> --stdin-json` (or `--old` / `--new`, `--dry-run`) |
| Edit line range | `delphi-cli edit-lines <file> --start N --end M --mode replace\|insert-before\|insert-after\|delete` |
| Create or overwrite file | `delphi-cli write <file> [--encoding windows-1252\|utf-8\|utf-8-bom] [--eol crlf\|lf]` |

## Common Rationalizations

| Excuse | Reality |
|--------|---------|
| "Git is already our backup" | Git does not protect uncommitted local changes and does not satisfy the mandatory pre-edit backup rule. Create the `.backup` copy anyway (and exclude it from `git add`). |
| "`delphi-cli` writes atomically and has `--dry-run`" | Atomic writes prevent partial I/O corruption, not logic or unintended-edit mistakes. Create the `.backup` copy anyway. |
| "It's just a 1-line hotfix / customer is waiting" | Running `cp -p` takes 5 milliseconds; fixing corrupted CP1252 accents in production takes much longer. |
| "The file is pure ASCII right now" | Delphi 7 ASCII files are still CP1252. Built-in tools silently convert them to UTF-8 the moment you insert an accent or `ç`. |
| "Built-in `read_file` or `grep` is faster for read-only work" | Standard `grep` misses CP1252 accents and UTF-8 readers corrupt bytes into `U+FFFD`. Use `delphi-cli` for reads and searches too. |
| "`.dfm` is just ASCII, so I can edit it directly" | `.dfm` files still require CRLF preservation and backup-before-edit. Use `delphi-cli` and leave `#231#227` escapes intact unless intentionally editing them. |
| "Creating `.backup` pollutes the repo" | Add `*.backup` to `.gitignore` or keep backups untracked — never skip the backup. |

## Red Flags — STOP

- Reaching for `read_file`, `edit_file`, `write_file`, or `grep` on a `.pas`, `.dfm`, `.dpr`, `.dpk`, or `.inc` file
- Running `delphi-cli replace`, `edit-lines`, or `write` on an existing file without first verifying a `.backup` copy exists
- Overwriting an existing `.backup` file instead of creating a timestamped backup
- Saying "Git is enough", "it's atomic", "it's just one line", or "the user said use whatever is fastest"

**Any of these means: STOP, create the raw backup first, and use `delphi-cli`.**
