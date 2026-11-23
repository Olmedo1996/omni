#!/usr/bin/env bash
# PostToolUse: formatea el archivo que Claude acaba de editar. Nunca bloquea.
input="$(cat)"
file="$(printf '%s' "$input" | jq -r '.tool_input.file_path // empty')"
[ -z "$file" ] || [ ! -f "$file" ] && exit 0
case "$file" in
  *.go)
    if command -v goimports >/dev/null; then goimports -w "$file"; else gofmt -w "$file"; fi ;;
  *.ts|*.tsx|*.js|*.jsx|*.json|*.css|*.md)
    (cd "$CLAUDE_PROJECT_DIR/web" 2>/dev/null && pnpm exec prettier --write "$file" >/dev/null 2>&1) || true ;;
esac
exit 0
