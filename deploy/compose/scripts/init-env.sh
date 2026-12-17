#!/usr/bin/env bash
# Crea deploy/compose/.env a partir de .env.example: pregunta el dominio y el SMTP y genera
# todos los secretos con la propia imagen de Omni (`omni config secrets`). Nunca sobrescribe
# un .env existente.
#
# Sin preguntas (CI o automatización): NONINTERACTIVE=1 y las variables DOMAIN, ACME_EMAIL,
# WIDGET_DOMAIN (opcional: widget.DOMAIN), SMTP_HOST, SMTP_PORT, SMTP_TLS, SMTP_USERNAME, SMTP_PASSWORD, SMTP_FROM y OMNI_VERSION.
# shellcheck source=deploy/compose/scripts/lib.sh
source "$(dirname "$0")/lib.sh"

[[ -f "$ENV_FILE" ]] && die "$ENV_FILE ya existe: no lo sobrescribo. Bórralo a mano si de verdad quieres empezar de cero (perderías los secretos)."

ask() { # ask VAR "pregunta" [defecto] [secreto]
  local var="$1" prompt="$2" def="${3:-}" secret="${4:-}" val=""
  if [[ "${NONINTERACTIVE:-}" == 1 ]]; then
    val="${!var:-$def}"
  else
    if [[ -n "$secret" ]]; then
      read -r -s -p "$prompt: " val; echo
    else
      read -r -p "$prompt${def:+ [$def]}: " val
    fi
    val="${val:-$def}"
  fi
  printf -v "$var" '%s' "$val"
}

ask OMNI_VERSION "Versión de Omni" "${OMNI_VERSION:-v0.1.0-beta.1}"
[[ "$OMNI_VERSION" =~ ^v[0-9] || "${ALLOW_ANY_VERSION:-}" == 1 ]] || die "la versión debe ser una etiqueta como v0.1.0-beta.1 (nunca latest)"
ask DOMAIN "Dominio (sin https://), o localhost para probar" "${DOMAIN:-}"
[[ -n "$DOMAIN" && "$DOMAIN" != *"/"* ]] || die "el dominio es obligatorio y va sin https:// ni rutas"
ask WIDGET_DOMAIN "Dominio del chat web para tu sitio (otro registro DNS a este servidor)" "${WIDGET_DOMAIN:-widget.$DOMAIN}"
[[ -n "$WIDGET_DOMAIN" && "$WIDGET_DOMAIN" != *"/"* && "$WIDGET_DOMAIN" != "$DOMAIN" ]] || die "el dominio del chat web va sin https:// ni rutas y no puede ser el del dashboard"
ask ACME_EMAIL "Email para Let's Encrypt" "${ACME_EMAIL:-}"
[[ "$ACME_EMAIL" == *@* ]] || die "el email de Let's Encrypt es obligatorio"
ask SMTP_HOST "Servidor SMTP" "${SMTP_HOST:-}"
[[ -n "$SMTP_HOST" ]] || die "el servidor SMTP es obligatorio"
ask SMTP_PORT "Puerto SMTP" "${SMTP_PORT:-587}"
ask SMTP_TLS "TLS del SMTP (starttls, tls o none)" "${SMTP_TLS:-starttls}"
ask SMTP_USERNAME "Usuario SMTP (vacío si no hay)" "${SMTP_USERNAME:-}"
ask SMTP_PASSWORD "Contraseña SMTP (no se muestra)" "${SMTP_PASSWORD:-}" secret
ask SMTP_FROM "Remitente, por ejemplo Omni <no-reply@$DOMAIN>" "${SMTP_FROM:-Omni <no-reply@$DOMAIN>}"

image="${OMNI_IMAGE:-ghcr.io/olmedo1996/omni}:$OMNI_VERSION"
echo "Generando secretos con $image ..."
secrets="$(docker run --rm "$image" config secrets)" || die "no pude ejecutar $image (¿existe la versión? ¿hay conexión con ghcr.io?)"

umask 077
cp .env.example "$ENV_FILE"
for kv in "OMNI_VERSION=$OMNI_VERSION" "DOMAIN=$DOMAIN" "WIDGET_DOMAIN=$WIDGET_DOMAIN" "ACME_EMAIL=$ACME_EMAIL" "SMTP_HOST=$SMTP_HOST" \
          "SMTP_PORT=$SMTP_PORT" "SMTP_TLS=$SMTP_TLS" "SMTP_USERNAME=$SMTP_USERNAME" \
          "SMTP_PASSWORD=$SMTP_PASSWORD" "SMTP_FROM=$SMTP_FROM"; do
  env_set "${kv%%=*}" "${kv#*=}"
done
while IFS= read -r line; do
  [[ "$line" == *=* ]] && env_set "${line%%=*}" "${line#*=}"
done <<< "$secrets"
[[ -n "${OMNI_IMAGE:-}" ]] && env_set OMNI_IMAGE "$OMNI_IMAGE"
[[ -n "${OMNI_WEB_IMAGE:-}" ]] && env_set OMNI_WEB_IMAGE "$OMNI_WEB_IMAGE"
chmod 600 "$ENV_FILE"

cat <<MSG
$ENV_FILE creado (solo lo puede leer tu usuario).
Guarda una copia cifrada fuera del servidor: sin SECRETS_ENCRYPTION_KEYS no se recuperan
las credenciales de los canales.

Siguiente paso:
  docker compose run --rm cli config check --connect
  docker compose up -d
MSG
