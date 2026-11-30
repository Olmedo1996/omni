#!/usr/bin/env bash
# Descarga Chatwoot como REFERENCIA de comportamiento en una carpeta hermana (fuera del repo) y
# la registra en tu .claude/settings.local.json (no versionado) para que Claude pueda leerla.
#   bash scripts/reference/chatwoot.sh            # última versión estable (tag vX.Y.Z)
#   CHATWOOT_TAG=v4.20.2 bash scripts/reference/chatwoot.sh
#   CHATWOOT_REF_DIR=~/code/ref/chatwoot bash scripts/reference/chatwoot.sh
# Reglas de uso: .claude/skills/chatwoot-ref/SKILL.md (estudiar comportamiento, nunca copiar código).
set -euo pipefail
cd "$(dirname "$0")/../.."
repo_root="$(pwd)"
dir="${CHATWOOT_REF_DIR:-$(dirname "$repo_root")/chatwoot}"
url="https://github.com/chatwoot/chatwoot.git"

tag="${CHATWOOT_TAG:-$(git ls-remote --tags --refs "$url" 'v*' | awk -F/ '{print $NF}' \
  | grep -E '^v[0-9]+\.[0-9]+\.[0-9]+$' | sort -V | tail -1)}"
[ -n "$tag" ] || { echo "No pude resolver la última versión de Chatwoot" >&2; exit 1; }

if [ -d "$dir/.git" ]; then
  echo "==> Actualizando $dir a $tag"
  git -C "$dir" fetch --depth 1 origin tag "$tag" && git -C "$dir" -c advice.detachedHead=false checkout -q "$tag"
else
  echo "==> Clonando Chatwoot $tag en $dir (clon superficial, ~300 MB)"
  git clone -q --depth 1 --branch "$tag" -c advice.detachedHead=false "$url" "$dir"
fi
dir="$(cd "$dir" && pwd)"

echo "==> Registrando la carpeta en .claude/settings.local.json (solo lectura para Claude)"
local_settings=".claude/settings.local.json"
[ -f "$local_settings" ] || echo '{}' > "$local_settings"
tmp="$(mktemp)"
jq --arg d "$dir" '
  .permissions.additionalDirectories = (((.permissions.additionalDirectories // []) + [$d]) | unique)
  | .permissions.deny = (((.permissions.deny // []) + ["Edit(/" + $d + "/**)", "Write(/" + $d + "/**)"]) | unique)
  | .env.CHATWOOT_REF_DIR = $d
' "$local_settings" > "$tmp" && mv "$tmp" "$local_settings"

if [ -f CLAUDE.local.md ] && ! grep -q 'CHATWOOT_REF_DIR' CLAUDE.local.md; then
  printf '\n## Referencia funcional\n- Chatwoot %s en `%s` (CHATWOOT_REF_DIR). Úsalo con /chatwoot-ref. Solo lectura.\n' "$tag" "$dir" >> CLAUDE.local.md
fi
echo "Listo: Chatwoot $tag en $dir. Reinicia Claude Code para que cargue la carpeta."
