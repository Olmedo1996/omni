# ADR-0032 · Valkey como servidor compatible Redis y S3 genérico

**Estado:** Accepted (Diego, 2026-12-05) · **Fecha:** 2026-11-23

## Decisión
- Usar **Valkey** (fork de Redis con licencia BSD, protocolo compatible) en desarrollo y en las instalaciones de referencia. El código usa un cliente Redis estándar (p. ej. `redis/go-redis` o `valkey-io/valkey-go`), así que funciona igual con Redis, Valkey o servicios gestionados compatibles.
- Almacenamiento de adjuntos vía **API S3 genérica** (AWS SDK v2 con endpoint configurable). En desarrollo se usa **RustFS** (Apache-2.0) en Docker. MinIO dejó de publicar imágenes de la edición comunitaria en Docker Hub, por eso no se usa por defecto. En producción: AWS S3, Cloudflare R2, Backblaze B2, Ceph, SeaweedFS, etc.

## Por qué
Licencias permisivas y sin lock-in, clave para self-hosted (ADR-0026) y la licencia del proyecto (ADR-0027).

## Por qué hace falta aunque Go maneje bien la concurrencia
Las goroutines resuelven la concurrencia **dentro de un proceso**. Con varias réplicas (ADR-0034) hace falta algo compartido y rápido entre ellas:
- **Fan-out de tiempo real**: un mensaje que entra por la réplica A tiene que llegar a los agentes conectados por WebSocket a la réplica B (pub/sub).
- **Presencia y "está escribiendo"**: datos efímeros con TTL que no deben ir a PostgreSQL.
- **Rate limiting** por tenant y por proveedor, compartido entre réplicas.
- **Caché** de lecturas frecuentes (permisos, configuración de inbox).
Valkey nunca es la fuente de verdad: si se pierde, el sistema sigue siendo correcto (la corrección la garantiza PostgreSQL) y solo se degrada el tiempo real. Las colas de trabajo van en PostgreSQL con River (ADR-0016), no en Valkey.

## Cómo se verifica
Tests de integración del adaptador de storage contra el contenedor S3 de desarrollo; ningún import de SDK específico fuera de `internal/platform/storage`.
