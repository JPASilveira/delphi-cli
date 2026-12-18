# delphi-cli

Ferramenta CLI e biblioteca Go (Linux e Windows) + **Skill para agentes de IA** para inspecionar, buscar, ler e editar arquivos de projetos **Delphi 7** (`Windows-1252` + `CRLF`) operando em **UTF-8**, sem corromper acentos, `ç`, BOM UTF-8 ou quebras de linha.

## Por que usar?

Projetos Delphi 7 gravam units (`.pas`, `.dpr`, `.dpk`, `.inc`) em **Windows-1252 (CP1252)** com quebras de linha **CRLF (`\r\n`)**, enquanto agentes de IA e ferramentas modernas operam em **UTF-8**. Editar ou buscar diretamente com ferramentas UTF-8 corrompe acentos/cedilhas, gera diffs gigantes de quebra de linha e faz buscas por palavras acentuadas falharem silenciosamente.

### Garantias
- **Padrão Delphi 7:** arquivos novos e arquivos só-ASCII são gravados em `windows-1252` com `CRLF` (`\r\n`).
- **Preservação automática:** arquivos existentes mantêm encoding (`windows-1252` ou `utf-8`), BOM UTF-8, fim de linha (`CRLF`/`LF`, mantendo linhas intocadas em arquivos mistos) e permissões.
- **Validação estrita CP1252:** caracteres sem representação em Windows-1252 (como `→` ou emojis) retornam erro explícito com caractere, codepoint Unicode, linha e coluna, sem modificar o arquivo.
- **Escrita atômica:** arquivo temporário no mesmo diretório + `Sync` + `Rename`.
- **Arquivos `.dfm`:** tratados como texto normal (sem reescrever escapes `#231#227` automaticamente).
- **Saída uniforme:** JSON em `stdout` sempre com `"success": true|false` (e `--raw` opcional em `read`/`search`). Flags são aceitas antes ou depois do caminho do arquivo.

---

## Instalação

### Via Go
```bash
go install github.com/jpasilveira/delphi-cli/cmd/delphi-cli@latest
```

### Build local (Linux e Windows)
```bash
# Testes e análise estática
go vet ./...
go test -race -v ./...

# Build Linux
go build -o delphi-cli ./cmd/delphi-cli

# Build Windows (x64)
GOOS=windows GOARCH=amd64 go build -o delphi-cli.exe ./cmd/delphi-cli
```

Garanta que o binário (`delphi-cli` ou `delphi-cli.exe`) esteja no `PATH`.

---

## Importando a Skill nos Agentes de IA

A skill pronta para importação está em [`skills/delphi-cli/SKILL.md`](skills/delphi-cli/SKILL.md) (no formato padrão [Agent Skills](https://agentskills.io/specification)). Ela garante que o agente:
1. **Use exclusivamente `delphi-cli`** ao ler, buscar ou editar arquivos Delphi (`.pas`, `.dfm`, `.dpr`, `.dpk`, `.inc`).
2. **Crie obrigatoriamente um backup byte a byte (`.backup`)** antes de qualquer modificação (sem sobrescrever backups existentes).

### Instalação global (usuário)

**Antigravity / Codex / Gemini CLI / Copilot CLI (`~/.agents/skills/`):**
```bash
mkdir -p ~/.agents/skills/delphi-cli
cp skills/delphi-cli/SKILL.md ~/.agents/skills/delphi-cli/SKILL.md
```

**Claude Code (`~/.claude/skills/`):**
```bash
mkdir -p ~/.claude/skills/delphi-cli
cp skills/delphi-cli/SKILL.md ~/.claude/skills/delphi-cli/SKILL.md
```

**Windows (PowerShell):**
```powershell
New-Item -ItemType Directory -Force "$HOME\.agents\skills\delphi-cli" | Out-Null
Copy-Item "skills\delphi-cli\SKILL.md" "$HOME\.agents\skills\delphi-cli\SKILL.md"

# Para Claude Code no Windows:
New-Item -ItemType Directory -Force "$HOME\.claude\skills\delphi-cli" | Out-Null
Copy-Item "skills\delphi-cli\SKILL.md" "$HOME\.claude\skills\delphi-cli\SKILL.md"
```

### Instalação por repositório
Copie `skills/delphi-cli/SKILL.md` para `.agents/skills/delphi-cli/SKILL.md` (ou `.claude/skills/delphi-cli/SKILL.md`) dentro do seu projeto Delphi.

---

## Referência Rápida dos Comandos

### `detect` — Inspecionar metadados
```bash
delphi-cli detect src/UExemplo.pas
```

### `read` — Ler arquivo inteiro ou faixa de linhas
```bash
delphi-cli read src/UExemplo.pas --start 25 --end 50 --numbered
delphi-cli read src/UExemplo.pas --start 25 --limit 20 --raw
```

### `search` — Buscar texto ou regex decodificando CP1252
```bash
delphi-cli search "Produção Automática" src/ --ext .pas,.dpr,.inc -i
delphi-cli search "Gerando .*Automática" src/UExemplo.pas --regex --context 2
delphi-cli search "Não foi possível" src/UExemplo.pas --raw
```

### `replace` — Substituição exata de trechos
Por padrão exige exatamente **1 ocorrência** (retornando as linhas duplicadas em caso de ambiguidade; use `--all` para substituir todas). Suporta `--dry-run`.

```bash
# Substituição simples via flags
delphi-cli replace src/UExemplo.pas \
  --old "Gerando Produção Automática..." \
  --new "Gerando Produção Automática (v2)..."

# Substituição multilinha ou em lote atômico via stdin JSON (ideal no Windows/PowerShell)
cat <<'EOF' | delphi-cli replace src/UExemplo.pas --stdin-json
{
  "edits": [
    {"old": "ShowMessage('Ação antiga');", "new": "ShowMessage('Ação nova');"},
    {"old": "Produção Automática", "new": "Produção Programada", "all": true}
  ]
}
EOF
```

### `edit-lines` — Substituir, inserir ou remover faixas de linhas
Modos: `replace` (padrão), `insert-before`, `insert-after`, `delete`. Aceita `--content` ou `stdin` (`--stdin`) e `--dry-run`.

```bash
delphi-cli edit-lines src/UExemplo.pas --start 32 --end 32 \
  --content "  LblStatus.Caption := 'Produção concluída';"

delphi-cli edit-lines src/UExemplo.pas --start 31 --mode insert-after --stdin <<'EOF'
  // Novo comentário com acentuação e ç
  ShowMessage('Operação realizada com sucesso!');
EOF

delphi-cli edit-lines src/UExemplo.pas --start 40 --end 42 --mode delete
```

### `write` — Criar ou sobrescrever arquivo completo
```bash
# Novo arquivo (grava automaticamente em windows-1252 + crlf)
delphi-cli write src/UNovaUnit.pas --content "unit UNovaUnit;"

# Via stdin (portável em Linux e Windows)
cat novo.pas | delphi-cli write src/UNovaUnit.pas

# Forçando encoding e fim de linha
delphi-cli write docs/notas.txt --encoding utf-8-bom --eol lf --content "Ação"
```

Aliases aceitos em `--encoding`: `windows-1252`, `cp1252`, `win-1252`, `ansi`, `utf-8`, `utf8`, `utf-8-bom`, `utf8-bom`.
