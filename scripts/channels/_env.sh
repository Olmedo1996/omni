# Carga .env para los scripts de canales. No imprime secretos.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/../.."
[ -f .env ] || { echo "Falta .env: ejecuta make bootstrap" >&2; exit 1; }
set -a; # shellcheck disable=SC1091
. ./.env; set +a
require() { for v in "$@"; do [ -n "${!v:-}" ] || { echo "Falta $v en .env (ver la guía del canal)" >&2; exit 1; }; done; }
