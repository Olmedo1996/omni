#!/usr/bin/env bash
# Instala el sistema base en Ubuntu/Debian, incluido WSL2. Idempotente. Después: bash scripts/bootstrap.sh
set -euo pipefail
say() { printf "\n\033[1;36m==> %s\033[0m\n" "$*"; }
is_wsl() { grep -qi microsoft /proc/version 2>/dev/null; }

say "Paquetes base"
sudo apt-get update -y
sudo apt-get install -y git curl ca-certificates gnupg jq build-essential unzip

say "GitHub CLI"
if ! command -v gh >/dev/null; then
  sudo mkdir -p -m 755 /etc/apt/keyrings
  curl -fsSL https://cli.github.com/packages/githubcli-archive-keyring.gpg | sudo tee /etc/apt/keyrings/githubcli-archive-keyring.gpg >/dev/null
  sudo chmod go+r /etc/apt/keyrings/githubcli-archive-keyring.gpg
  echo "deb [arch=$(dpkg --print-architecture) signed-by=/etc/apt/keyrings/githubcli-archive-keyring.gpg] https://cli.github.com/packages stable main" \
    | sudo tee /etc/apt/sources.list.d/github-cli.list >/dev/null
  sudo apt-get update -y && sudo apt-get install -y gh
fi

say "mise (versiones de Go, Node, pnpm y herramientas)"
if ! command -v mise >/dev/null; then curl -fsSL https://mise.run | sh; fi
export PATH="$HOME/.local/bin:$PATH"
grep -q 'mise activate' "$HOME/.bashrc" 2>/dev/null || echo 'eval "$($HOME/.local/bin/mise activate bash)"' >> "$HOME/.bashrc"

say "Docker"
if is_wsl; then
  echo "WSL detectado: usa Docker Desktop en Windows con la integración WSL activada (Settings → Resources → WSL integration)."
elif ! command -v docker >/dev/null; then
  curl -fsSL https://get.docker.com | sh
  sudo usermod -aG docker "$USER"
  echo "Cierra sesión y vuelve a entrar para usar docker sin sudo."
fi

say "Claude Code"
if ! command -v claude >/dev/null; then curl -fsSL https://claude.ai/install.sh | bash; fi

say "Hecho. Abre una terminal nueva y ejecuta: bash scripts/bootstrap.sh"
echo "Recomendado: gh auth login"
