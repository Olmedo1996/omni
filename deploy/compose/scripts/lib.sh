# shellcheck shell=bash
# Funciones comunes de los scripts de deploy/compose (spec 0025). No se ejecuta solo.
set -euo pipefail

# Todo corre desde deploy/compose, donde están docker-compose.yml y .env. OMNI_ENV_FILE
# elige otro archivo (make prod-local-up usa .env.local).
COMPOSE_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$COMPOSE_DIR"
ENV_FILE="${OMNI_ENV_FILE:-.env}"

die() { echo "error: $*" >&2; exit 1; }

require_env() {
  [[ -f "$ENV_FILE" ]] || die "falta $ENV_FILE en $COMPOSE_DIR: créalo con ./scripts/init-env.sh"
}

# env_get KEY: el valor de KEY en .env, sin comentario final ni comillas. .env no se carga
# con `source`: un valor como SMTP_FROM=Omni <a@b.c> rompería el shell.
env_get() {
  awk -v k="$1" '
    index($0, k "=") == 1 {
      v = substr($0, length(k) + 2)
      sub(/[[:space:]]+#.*$/, "", v)
      sub(/^[[:space:]]+/, "", v); sub(/[[:space:]]+$/, "", v)
      if (v ~ /^".*"$/ || v ~ /^'\''.*'\''$/) v = substr(v, 2, length(v) - 2)
      print v; exit
    }' "$ENV_FILE"
}

# env_set KEY VALUE: cambia (o añade) KEY en .env sin tocar el resto. El valor viaja por el
# entorno, así ningún carácter suyo se interpreta. Si tiene espacios o símbolos va entre
# comillas simples, que Docker Compose lee tal cual (sin sustituir $).
env_set() {
  local tmp
  [[ "$2" != *"'"* ]] || die "el valor de $1 no puede llevar comillas simples"
  tmp="$(mktemp "$ENV_FILE.XXXXXX")"
  K="$1" V="$2" awk '
    BEGIN { k = ENVIRON["K"]; v = ENVIRON["V"]; if (v ~ /[[:space:]#<>"$\\`]/) v = "\047" v "\047" }
    index($0, k "=") == 1 || index($0, "# " k "=") == 1 { if (!done) print k "=" v; done = 1; next }
    { print }
    END { if (!done) print k "=" v }' "$ENV_FILE" > "$tmp"
  chmod 600 "$tmp"
  mv "$tmp" "$ENV_FILE"
}

# shellcheck disable=SC2086 # COMPOSE_EXTRA son varias opciones a propósito
compose() { docker compose --env-file "$ENV_FILE" ${COMPOSE_EXTRA:-} "$@"; }

# lock NAME: un solo script con ese nombre a la vez.
lock() {
  exec 9> ".$1.lock"
  flock -n 9 || die "ya hay otro $1 en marcha"
}
