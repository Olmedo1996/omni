# ADR-0043 · Caddy como proxy de la instalación de producción

**Estado:** Accepted (Diego aprobó las recomendaciones de la spec 0025, 2026-12-15) · **Fecha:** 2026-12-15

## Contexto
La instalación self-hosted (spec 0025) necesita HTTPS con certificado válido, servir el dashboard compilado, pasar la API, los webhooks y el WebSocket de tiempo real al backend, y no exponer PostgreSQL ni Valkey. Chatwoot deja el proxy y el certificado a quien instala (nginx más certbot fuera del compose, `deployment/setup_20.04.sh`), y es el paso donde más instalaciones se atascan. CLAUDE.md pide una ADR para infraestructura nueva.

## Decisión
El compose de producción incluye Caddy 2 (`caddy:2.11-alpine`) como único servicio con puertos publicados. Pide y renueva el certificado de `DOMAIN` con Let's Encrypt, sirve el dashboard desde la imagen `omni-web` y pasa `/api/*`, `/webhooks/*`, `/healthz` y `/readyz` a `api:8080`. Quien ya tenga su propio proxy puede quitar el servicio `web` y servir los archivos de la imagen `omni-web` con su proxy (la guía trae el ejemplo de nginx).

## Alternativas consideradas
| Opción | Pros | Contras |
|---|---|---|
| Caddy en el compose | HTTPS automático sin pasos extra; WebSocket y HTTP/3 sin configuración; Caddyfile de 40 líneas | Un contenedor más; quien tenga proxy propio debe quitarlo |
| nginx más certbot en el compose | Conocido por más gente | Renovación con un segundo contenedor o cron; más configuración para WebSocket y cabeceras |
| Traefik | Descubre servicios por etiquetas | Configuración más larga para un solo dominio; más superficie |
| Sin proxy (como Chatwoot) | Compose más corto | Cada instalación resuelve HTTPS por su cuenta; el paso más frágil queda fuera de nuestras pruebas |

## Consecuencias
Positivas: una instalación nueva tiene HTTPS al primer `up`; el CI prueba el mismo proxy que usan las instalaciones (`prod-compose`). La API solo confía en `X-Forwarded-For` de la red `edge` (`TRUSTED_PROXIES`).
Negativas: el volumen `caddy_data` guarda los certificados y no debe borrarse (Let's Encrypt limita las emisiones por dominio).
Riesgos: un puerto 80 o 443 ocupado impide arrancar; `HTTP_PORT` y `HTTPS_PORT` permiten cambiarlos y la guía explica cómo detectarlo.

## Cómo se verifica
`.github/workflows/prod-compose.yml` levanta el compose con `DOMAIN=localhost` y comprueba HTTPS, dashboard, `/setup`, login, WebSocket por Caddy (y el rechazo de otro origen), email, copia y restauración (`scripts/prod-local.sh smoke`).

## Referencias
`specs/0025-self-hosted-production/spec.md`, `docs/research/chatwoot-self-hosting.md`, `deploy/compose/Caddyfile`.
