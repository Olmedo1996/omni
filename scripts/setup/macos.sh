#!/usr/bin/env bash
# Instala el sistema base en macOS. Idempotente. Después: bash scripts/bootstrap.sh
set -euo pipefail
say() { printf "\n\033[1;36m==> %s\033[0m\n" "$*"; }

if ! command -v brew >/dev/null; then
  say "Instalando Homebrew"
  /bin/bash -c "$(curl -fsSL https://raw.githubusercontent.com/Homebrew/install/HEAD/install.sh)"
  eval "$(/opt/homebrew/bin/brew shellenv 2>/dev/null || /usr/local/bin/brew shellenv)"
fi

say "Paquetes base"
brew install git gh jq mise

say "Docker (OrbStack: ligero y rápido en macOS; si prefieres Docker Desktop, instálalo y omite este paso)"
if ! command -v docker >/dev/null; then brew install --cask orbstack; fi

say "Activar mise en tu shell"
shell_rc="$HOME/.zshrc"; [ -n "${BASH_VERSION:-}" ] && [ "$(basename "$SHELL")" = bash ] && shell_rc="$HOME/.bashrc"
grep -q 'mise activate' "$shell_rc" 2>/dev/null || echo 'eval "$(mise activate '"$(basename "$SHELL")"')"' >> "$shell_rc"

say "Claude Code"
if ! command -v claude >/dev/null; then curl -fsSL https://claude.ai/install.sh | bash; fi

say "Hecho. Abre una terminal nueva, inicia OrbStack/Docker y ejecuta: bash scripts/bootstrap.sh"
echo "Recomendado: gh auth login"
