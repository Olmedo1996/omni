#!/usr/bin/env bash
# Comprueba que el entorno de desarrollo está completo. No modifica nada.
set -uo pipefail
cd "$(dirname "$0")/.."

ok=0; warn=0; fail=0
pass() { printf "  \033[32m✔\033[0m %s\n" "$*"; ok=$((ok+1)); }
wrn()  { printf "  \033[33m!\033[0m %s\n" "$*"; warn=$((warn+1)); }
err()  { printf "  \033[31m✘\033[0m %s\n" "$*"; fail=$((fail+1)); }

need() { # need <comando> <obligatorio:1|0> <pista>
  if command -v "$1" >/dev/null 2>&1; then pass "$1 ($("$1" --version 2>/dev/null | head -1))"
  elif [ "$2" = 1 ]; then err "$1 no encontrado. $3"
  else wrn "$1 no encontrado. $3"; fi
}

echo "Sistema base"
need git 1 "Instálalo con scripts/setup/*"
need gh 0 "GitHub CLI: útil para PRs (gh auth login)"
need jq 1 "Los hooks de Claude Code lo necesitan"
need mise 1 "Gestor de versiones: scripts/setup/*"
need docker 1 "Docker Desktop / OrbStack / Docker Engine"
need claude 1 "Claude Code: curl -fsSL https://claude.ai/install.sh | bash"

echo "Herramientas del proyecto (mise install)"
for t in go node pnpm sqlc goose golangci-lint oapi-codegen govulncheck goimports gitleaks; do
  need "$t" 1 "Ejecuta: make bootstrap"
done

echo "Docker"
if docker info >/dev/null 2>&1; then pass "daemon de Docker en marcha"
  if docker compose version >/dev/null 2>&1; then pass "docker compose disponible"; else err "falta docker compose v2"; fi
else err "Docker no responde: ábrelo o inicia el servicio"; fi

echo "Repositorio"
[ -f .env ] && pass ".env presente" || err ".env no existe: make bootstrap"
[ -f CLAUDE.local.md ] && pass "CLAUDE.local.md presente" || wrn "CLAUDE.local.md no existe (opcional): make bootstrap"
git check-ignore -q .env && pass ".env ignorado por git" || err ".env NO está ignorado por git"
[ -x .claude/hooks/protect-files.sh ] && pass "hooks de Claude ejecutables" || err "hooks sin permiso de ejecución: make bootstrap"

echo "Puertos (avisos si ya están ocupados por otra cosa)"
for p in 5432 6379 9000 1025 8025; do
  if (exec 3<>"/dev/tcp/127.0.0.1/$p") 2>/dev/null; then
    docker compose ps --format '{{.Ports}}' 2>/dev/null | grep -qE ":$p(-[0-9]+)?->" && pass "puerto $p usado por omni-dev" || wrn "puerto $p ocupado por otro proceso (cámbialo en .env)"
  else pass "puerto $p libre"; fi
done

printf "\nResultado: %d ok, %d avisos, %d errores\n" "$ok" "$warn" "$fail"
[ "$fail" -eq 0 ]
