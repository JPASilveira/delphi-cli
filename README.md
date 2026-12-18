# delphi-cli

Ferramenta CLI e biblioteca Go (Linux, macOS e Windows) + **Skill para agentes de IA** para inspecionar, buscar, ler e editar arquivos de projetos **Delphi 7** (`Windows-1252` + `CRLF`) operando em **UTF-8**, sem corromper acentos, `ç`, BOM UTF-8 ou quebras de linha.

## Por que usar?

Projetos Delphi 7 gravam units e forms (`.pas`, `.dfm`, `.dpr`, `.dpk`, `.inc`) em **Windows-1252 (CP1252)** com quebras de linha **CRLF (`\r\n`)**, enquanto agentes de IA e ferramentas modernas operam em **UTF-8**. Ler, buscar ou editar diretamente com ferramentas UTF-8 corrompe acentos/cedilhas, gera diffs gigantes de quebra de linha e faz buscas por palavras acentuadas falharem silenciosamente.

### Garantias
- **Padrão Delphi 7:** arquivos novos e arquivos só-ASCII são gravados em `windows-1252` com `CRLF` (`\r\n`).
- **Preservação automática:** arquivos existentes mantêm encoding (`windows-1252` ou `utf-8`), BOM UTF-8, fim de linha (`CRLF`/`LF`, preservando linhas intocadas em arquivos mistos) e permissões.
- **Validação estrita CP1252:** caracteres sem representação em Windows-1252 (como `→` ou emojis) retornam erro explícito com caractere, codepoint Unicode, linha e coluna, sem modificar o arquivo.
- **Escrita atômica:** arquivo temporário no mesmo diretório + `Sync` + `Rename`.
- **Arquivos `.dfm`:** tratados como texto normal (sem reescrever escapes `#231#227` automaticamente).
- **Saída uniforme:** JSON em `stdout` sempre com `"success": true|false` (e `--raw` opcional em `read`/`search`). Flags são aceitas antes ou depois do caminho do arquivo.

---

## Guia de Instalação Passo a Passo

### Passo 1 — Instalar o Go (pré-requisito)

É necessário ter o **Go 1.21 ou superior** instalado.

#### Windows
1. Baixe o instalador oficial `.msi` para Windows em **[https://go.dev/dl/](https://go.dev/dl/)** (ex.: `go1.xx.x.windows-amd64.msi`) **ou** instale via Winget no PowerShell:
   ```powershell
   winget install GoLang.Go
   ```
2. Execute o instalador mantendo as opções padrão (ele instala em `C:\Program Files\Go` e configura o `PATH` automaticamente).
3. **Feche e abra um novo PowerShell/CMD** para carregar o novo `PATH`.
4. Verifique se funcionou:
   ```powershell
   go version
   ```

#### Linux
Baixe o pacote oficial em **[https://go.dev/dl/](https://go.dev/dl/)** (recomendado para garantir Go 1.21+) ou instale via gerenciador da distribuição:
```bash
# Exemplo Ubuntu/Debian (confira se a versão é >= 1.21)
sudo apt update && sudo apt install -y golang-go
go version
```

#### macOS
```bash
brew install go
go version
```

---

### Passo 2 — Instalar o `delphi-cli`

#### Opção A — Instalação rápida via `go install` *(Recomendada — não precisa clonar o repositório)*

Execute no PowerShell (Windows) ou terminal (Linux/macOS):
```bash
go install github.com/jpasilveira/delphi-cli/cmd/delphi-cli@latest
```

O `go install` compila e salva o executável em:
- **Windows:** `%USERPROFILE%\go\bin\delphi-cli.exe`
- **Linux / macOS:** `~/go/bin/delphi-cli`

Teste se o comando já está disponível no `PATH`:
```bash
delphi-cli --help
```

##### Se aparecer `'delphi-cli' não é reconhecido` (ou `command not found`)
A pasta `bin` do Go ainda não está no seu `PATH`. Adicione-a uma única vez:

- **Windows (PowerShell):**
  ```powershell
  $goBin = Join-Path (go env GOPATH) "bin"
  $userPath = [Environment]::GetEnvironmentVariable("Path", "User")
  if ($userPath -notlike "*$goBin*") {
    $newPath = (@($userPath -split ';' | Where-Object { $_ }) + $goBin) -join ';'
    [Environment]::SetEnvironmentVariable("Path", $newPath, "User")
  }
  ```
  Depois **feche e abra um novo PowerShell** e rode `delphi-cli --help`.

- **Linux / macOS:**
  ```bash
  echo 'export PATH="$PATH:$(go env GOPATH)/bin"' >> ~/.bashrc   # ou ~/.zshrc
  source ~/.bashrc                                               # ou source ~/.zshrc
  delphi-cli --help
  ```

#### Opção B — Clonando o repositório (build manual)

Use esta opção se quiser compilar localmente ou contribuir com o projeto:
```bash
git clone https://github.com/jpasilveira/delphi-cli.git
cd delphi-cli

# Linux / macOS
go build -o delphi-cli ./cmd/delphi-cli

# Windows (PowerShell)
go build -o delphi-cli.exe ./cmd/delphi-cli
```
Depois mova o binário gerado (`delphi-cli` ou `delphi-cli.exe`) para uma pasta incluída no seu `PATH`.

---

### Passo 3 — Instalar / Importar a Skill nos Agentes de IA

A skill segue o padrão [Agent Skills](https://agentskills.io/specification) ([`skills/delphi-cli/SKILL.md`](skills/delphi-cli/SKILL.md)) e garante que o agente:
1. **Use exclusivamente `delphi-cli`** ao ler, buscar ou editar arquivos Delphi (`.pas`, `.dfm`, `.dpr`, `.dpk`, `.inc`).
2. **Crie obrigatoriamente um backup byte a byte (`.backup`)** antes de qualquer modificação, sem sobrescrever backups anteriores.

> **Importante:** se você instalou o `delphi-cli` via `go install` (sem fazer `git clone`), use a **Opção 3A** abaixo para baixar a skill diretamente do GitHub.

#### Opção 3A — Sem clonar o repositório *(download direto do GitHub — recomendada)*

##### Windows (PowerShell) — Instalação global (vale para todos os projetos)

**Antigravity / Codex / Gemini CLI / Copilot CLI (`~/.agents/skills/`):**
```powershell
$skillDir = "$HOME\.agents\skills\delphi-cli"
New-Item -ItemType Directory -Force $skillDir | Out-Null
Invoke-WebRequest `
  -Uri "https://raw.githubusercontent.com/jpasilveira/delphi-cli/main/skills/delphi-cli/SKILL.md" `
  -OutFile "$skillDir\SKILL.md"
```

**Claude Code (`~/.claude/skills/`):**
```powershell
$skillDir = "$HOME\.claude\skills\delphi-cli"
New-Item -ItemType Directory -Force $skillDir | Out-Null
Invoke-WebRequest `
  -Uri "https://raw.githubusercontent.com/jpasilveira/delphi-cli/main/skills/delphi-cli/SKILL.md" `
  -OutFile "$skillDir\SKILL.md"
```

##### Linux / macOS — Instalação global (vale para todos os projetos)

**Antigravity / Codex / Gemini CLI / Copilot CLI (`~/.agents/skills/`):**
```bash
mkdir -p ~/.agents/skills/delphi-cli
curl -fsSL "https://raw.githubusercontent.com/jpasilveira/delphi-cli/main/skills/delphi-cli/SKILL.md" \
  -o ~/.agents/skills/delphi-cli/SKILL.md
```

**Claude Code (`~/.claude/skills/`):**
```bash
mkdir -p ~/.claude/skills/delphi-cli
curl -fsSL "https://raw.githubusercontent.com/jpasilveira/delphi-cli/main/skills/delphi-cli/SKILL.md" \
  -o ~/.claude/skills/delphi-cli/SKILL.md
```

##### Instalação apenas em um projeto Delphi específico
Execute dentro da pasta raiz do seu projeto Delphi:

- **Windows (PowerShell):**
  ```powershell
  New-Item -ItemType Directory -Force ".agents\skills\delphi-cli" | Out-Null
  Invoke-WebRequest `
    -Uri "https://raw.githubusercontent.com/jpasilveira/delphi-cli/main/skills/delphi-cli/SKILL.md" `
    -OutFile ".agents\skills\delphi-cli\SKILL.md"
  ```
  *(Para Claude Code por projeto, use `.claude\skills\delphi-cli\SKILL.md`.)*

- **Linux / macOS:**
  ```bash
  mkdir -p .agents/skills/delphi-cli
  curl -fsSL "https://raw.githubusercontent.com/jpasilveira/delphi-cli/main/skills/delphi-cli/SKILL.md" \
    -o .agents/skills/delphi-cli/SKILL.md
  ```

#### Opção 3B — Se você clonou o repositório localmente

Execute **dentro da pasta `delphi-cli`** clonada:

- **Windows (PowerShell):**
  ```powershell
  # Antigravity / Codex / Gemini CLI / Copilot CLI
  New-Item -ItemType Directory -Force "$HOME\.agents\skills\delphi-cli" | Out-Null
  Copy-Item "skills\delphi-cli\SKILL.md" "$HOME\.agents\skills\delphi-cli\SKILL.md"

  # Claude Code
  New-Item -ItemType Directory -Force "$HOME\.claude\skills\delphi-cli" | Out-Null
  Copy-Item "skills\delphi-cli\SKILL.md" "$HOME\.claude\skills\delphi-cli\SKILL.md"
  ```

- **Linux / macOS:**
  ```bash
  # Antigravity / Codex / Gemini CLI / Copilot CLI
  mkdir -p ~/.agents/skills/delphi-cli
  cp skills/delphi-cli/SKILL.md ~/.agents/skills/delphi-cli/SKILL.md

  # Claude Code
  mkdir -p ~/.claude/skills/delphi-cli
  cp skills/delphi-cli/SKILL.md ~/.claude/skills/delphi-cli/SKILL.md
  ```

#### Confirmar a instalação da skill
Verifique se o arquivo `SKILL.md` foi criado e **reinicie a sessão do agente** para que a skill seja carregada:
```powershell
# Windows (PowerShell)
Get-Item "$HOME\.agents\skills\delphi-cli\SKILL.md"
```
```bash
# Linux / macOS
ls -lh ~/.agents/skills/delphi-cli/SKILL.md
```

---

## Onde os Backups da Skill são Salvos?

Antes de modificar qualquer arquivo Delphi existente, a skill instrui o agente a criar uma cópia byte a byte no **mesmo diretório do arquivo editado**:
- **1º backup:** `<arquivo>.backup` (ex.: `src/UExemplo.pas.backup`)
- **Se já existir um `.backup`:** `<arquivo>.YYYYMMDD-HHMMSS.backup` (ex.: `src/UExemplo.pas.20261218-153000.backup`), garantindo que o backup original nunca seja sobrescrito.

**Dica:** adicione `*.backup` ao `.gitignore` do seu projeto Delphi para evitar enviar backups acidentalmente para o Git.

---

## Solução de Problemas Comuns

| Erro / Sintoma | Causa | Como resolver |
|---|---|---|
| `'go' não é reconhecido como um comando interno ou externo` | Go não instalado ou terminal aberto antes da instalação | Instale o Go em [go.dev/dl](https://go.dev/dl/) e **abra um novo terminal**. |
| `'delphi-cli' não é reconhecido...` / `command not found` | A pasta `bin` do Go (`%USERPROFILE%\go\bin` ou `~/go/bin`) não está no `PATH` | Execute o comando de configuração do `PATH` no **Passo 2** e reabra o terminal. |
| `Copy-Item : Cannot find path 'skills\delphi-cli\SKILL.md'` | Você instalou via `go install` sem clonar o repositório e tentou copiar um arquivo local | Use a **Opção 3A** (`Invoke-WebRequest` no PowerShell ou `curl` no Linux/macOS) para baixar a skill direto do GitHub. |
| `cannot encode character '...' (U+XXXX) in windows-1252` | O texto contém um caractere que não existe em Windows-1252 (ex.: emoji ou `→`) | Comportamento proposital para evitar corrupção no Delphi 7. Remova/substitua o caractere na linha/coluna indicada. |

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
```

**Substituição multilinha ou em lote atômico via `--stdin-json`:**

- **Linux / macOS (Bash):**
  ```bash
  cat <<'EOF' | delphi-cli replace src/UExemplo.pas --stdin-json
  {
    "edits": [
      {"old": "ShowMessage('Ação antiga');", "new": "ShowMessage('Ação nova');"},
      {"old": "Produção Automática", "new": "Produção Programada", "all": true}
    ]
  }
  EOF
  ```

- **Windows (PowerShell):**
  ```powershell
  @'
  {
    "edits": [
      {"old": "ShowMessage('Ação antiga');", "new": "ShowMessage('Ação nova');"},
      {"old": "Produção Automática", "new": "Produção Programada", "all": true}
    ]
  }
  '@ | delphi-cli replace src\UExemplo.pas --stdin-json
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

---

## Desenvolvimento e Testes

```bash
# Análise estática e testes com detector de race
go vet ./...
go test -race -v ./...

# Cross-compile para Windows a partir do Linux/macOS
GOOS=windows GOARCH=amd64 go build -o delphi-cli.exe ./cmd/delphi-cli
```
