# ADR-0040 · Cifrado de credenciales de proveedor en la aplicación (AES-256-GCM con claves por variable de entorno)

**Estado:** Accepted (Diego, 2026-12-11) · **Fecha:** 2026-12-11

## Contexto
Las conexiones de canal guardan secretos de terceros (token de WhatsApp, token de un bot, contraseñas IMAP/SMTP). [MULTITENANCY_SECURITY §6](../MULTITENANCY_SECURITY.md) exige cifrarlos, no devolverlos al frontend y descifrarlos solo en el adaptador. Chatwoot cifra solo si el administrador lo configuró y por eso muchas instalaciones los guardan en claro (F10 y F12 de [chatwoot-data-model](../research/chatwoot-data-model.md)). omni debe funcionar igual en SaaS y en instalación propia sin servicios gestionados obligatorios ([ADR-0026](0026-deployment-saas-and-self-hosted.md)). Otras specs guardarán más secretos (OIDC por empresa, ADR-0031; OAuth de buzones, 0022).

## Decisión
- Paquete `internal/platform/credcrypt` con `Seal(plaintext, aad)` y `Open(blob, aad)` usando **AES-256-GCM** (biblioteca estándar de Go, `crypto/aes` + `crypto/cipher`).
- Las claves se leen de `SECRETS_ENCRYPTION_KEYS` (`id:base64,id:base64`, cada una de 32 bytes). **La primera cifra**; **todas descifran**. El `id` (entero pequeño) se guarda junto a cada dato (`key_id`) para saber con qué clave se cifró y poder rotar sin parar el servicio.
- Cada cifrado usa un nonce aleatorio de 12 bytes nuevo y el formato `versión(1) ‖ nonce(12) ‖ texto cifrado ‖ etiqueta`.
- **AAD** (datos autenticados, no secretos) de longitud fija = `tenant_id` (16 bytes) `‖ id de la fila` (16 bytes) `‖ propósito` (`credentials-v1`, `webhook-v1`) y el byte de versión del formato: un secreto copiado a otra fila o a otra empresa no se descifra, y no se puede cambiar la versión sin que falle.
- Una fila puede guardar varios blobs con el mismo `key_id`: se cifran en la misma operación y la rotación los reencripta a la vez.
- La variable es **obligatoria** en producción para los roles `api`, `worker` y `all`; el proceso no arranca sin ella. En desarrollo y test hay una clave fija conocida, nunca válida en producción (mismo patrón que `AUTH_SECRET`).
- Solo el módulo dueño del dato descifra (en la spec 0008, `integrations`). La API nunca devuelve secretos.
- La rotación completa (añadir clave nueva, reencriptar con un job, retirar la antigua) es de la spec 0017; esta ADR deja el formato preparado.

## Alternativas consideradas
| Opción | Pros | Contras |
|---|---|---|
| **AES-256-GCM en la aplicación, claves por variable de entorno (elegida)** | Sin infraestructura nueva; igual en SaaS y propia; la base de datos no ve la clave; rotable con `key_id` | La clave vive en el entorno del proceso; quien lea la memoria o el entorno la obtiene |
| `pgcrypto` en PostgreSQL | Sin código de cifrado | La clave pasa por SQL (puede quedar en logs de consultas y estadísticas); acopla a la base de datos |
| KMS o Vault externo (envelope encryption) | La clave maestra no está en el entorno; auditoría de uso | Servicio obligatorio nuevo: choca con ADR-0026; latencia y disponibilidad extra; puede añadirse después detrás de la misma interfaz |
| Cifrado determinista (como Chatwoot en Telegram) | Permite buscar y exigir unicidad sobre el valor cifrado | Filtra igualdad entre valores; innecesario porque el id externo es un dato aparte y no secreto |
| Guardar en claro con permisos de BD | Simple | Incumple F12; una fuga de la BD o de un backup expone todos los proveedores |

## Consecuencias
- Positivas: cifrado obligatorio y uniforme; una fuga de la base de datos o de un backup no expone credenciales; sin dependencias nuevas.
- Negativas: una variable de entorno más y una clave que custodiar y respaldar: **perderla deja las credenciales ilegibles** (hay que reconectar cada canal). Documentarlo en la guía de instalación (0034) y de backups.
- Riesgos y mitigaciones: clave filtrada en el entorno → rotación (0017) y recomendar un gestor de secretos del despliegue; reutilización de nonce (rompería GCM) → nonce aleatorio de 96 bits por cifrado y límite práctico de cifrados por clave muy por debajo del umbral de colisión para este volumen; clave de desarrollo en producción → el arranque en `production` rechaza la clave conocida.

## Cómo se verifica
- Tests unitarios de `platform/credcrypt`: round trip, AAD distinta falla, clave desconocida falla con error claro, manipulación detectada, nonces distintos.
- Test de integración: tras conectar, el texto en claro de la credencial no aparece en ninguna columna de `channel_connections`.
- Test de configuración: `production` sin `SECRETS_ENCRYPTION_KEYS` o con la clave de desarrollo no arranca.
- Revisión (`architect`, `reviewer`): ningún paquete fuera de `integrations` importa `secrets.Open` para datos de conexión.

## Referencias
- [MULTITENANCY_SECURITY §6](../MULTITENANCY_SECURITY.md), [chatwoot-inboxes-connections](../research/chatwoot-inboxes-connections.md) §3.
- NIST SP 800-38D (GCM): https://csrc.nist.gov/pubs/sp/800/38/d/final
