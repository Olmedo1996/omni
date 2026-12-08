# 0005 · Suite de aislamiento entre empresas

**Estado:** Implemented (2026-12-07; aprobada por Diego el 2026-12-07) · **Módulo dueño:** platform (`tests/isolation`, `tests/testkit`) · **Fecha:** 2026-12-07

> Cuarta spec de la Fase 1 en el backlog de la [spec 0000](../0000-mvp-scope/spec.md#16-backlog-ordenado-de-specs). Depende de la [0004](../0004-tenancy-memberships/spec.md). Cubre [MULTITENANCY_SECURITY.md §9](../../docs/MULTITENANCY_SECURITY.md) y aporta al hito H1 ("dos empresas en paralelo sin verse"). Investigación: [chatwoot-tenant-isolation.md](../../docs/research/chatwoot-tenant-isolation.md). En este documento, **empresa** = tenant; A es la empresa atacante y B la atacada.

## 1. Problema

Hoy el aislamiento se prueba a mano: cada spec escribe sus casos "A no ve B" dentro de su módulo. Nada obliga a hacerlo, así que una operación, tabla o job nuevo puede llegar sin ninguna prueba y `make check` sigue en verde.

En Chatwoot ([investigación](../../docs/research/chatwoot-tenant-isolation.md)) el aislamiento depende de que cada controlador filtre bien, sin segunda barrera en la base de datos ni suite común, y ha producido fallos publicados: aceptar la empresa en el cuerpo de la petición (CVE-2026-72719), aceptar ids de otra empresa sin comprobarlos y una inyección SQL que leía datos de otras empresas.

## 2. Objetivos / No objetivos

### Objetivos
- Que sea **imposible añadir** una operación de la API, una tabla o un job sin decir cómo se aísla: si falta, falla la comprobación.
- Atacar automáticamente, desde A, cada operación de empresa, cada tabla de empresa y cada job de empresa.
- Revisar las claves de Valkey.
- Probar dos empresas trabajando a la vez (hito H1).
- Dejar ayudas de test compartidas y un sitio claro donde cada spec posterior añade sus casos.

### No objetivos
- Permisos por rol dentro de una empresa (los cubre la spec de cada operación).
- Revisión de logs.
- Pruebas de carga (0016).
- Cambios de producto. Excepción: un fallo real que encuentre la suite se corrige en esta spec (§5.7).
- Código simulado para tiempo real, adjuntos, búsqueda o IA: no existen todavía (§5.6).
- Capa de caché.
- Mover los tests de módulo: siguen junto a su código.

## 3. Actores, tenant y permisos

- **Quien desarrolla una spec** (persona o Claude): declara sus operaciones y jobs en el archivo de registro de su módulo y siembra ahí datos para sus tablas.
- **CI y `make`:** `make check` comprueba las declaraciones (sin Docker); `make test-int` ejecuta los ataques (con Docker).
- **En los tests:** el atacante es un **admin** de A, para que un 403 por rol no oculte un fallo de aislamiento. A y B no comparten ninguna persona.

No hay permisos, roles ni rutas nuevas.

## 4. Flujos

### Principal: añadir algo nuevo
1. Una spec posterior añade una operación al contrato, una tabla en una migración o un job.
2. `make check` falla si la operación o el job no están declarados, y dice cuál falta.
3. Quien desarrolla lo declara en el archivo de registro de su módulo: la clase y, si es de empresa, los datos de B que los ataques necesitan (p. ej. el id de un objeto de B).
4. `make test-int` ejecuta los ataques. Si la tabla nueva no tiene filas de B en los datos de prueba, falla y la nombra.

### Alternativos y de fallo
- Se borra o renombra una operación, job o tabla y queda su declaración → falla (declaración sobrante).
- Un ataque tiene éxito → el test falla diciendo la operación o tabla y qué se filtró o cambió.

## 5. Reglas de negocio e invariantes

### 5.1 Declaración obligatoria
- Cada operación del contrato OpenAPI es exactamente una de:

| Clase | Significa | Hoy (33) |
|---|---|---|
| **de empresa** | Actúa sobre la empresa activa de la sesión | 10: `getTenant`, `updateTenant`, `listMembers`, `updateMember`, `removeMember`, `leaveTenant`, `listInvitations`, `createInvitation`, `resendInvitation`, `revokeInvitation` |
| **de usuario** | Actúa sobre la persona, con o sin empresa activa | 11: `getMe`, `updateMe`, `logout`, `changePassword`, `listSessions`, `revokeSession`, `revokeOtherSessions`, `createTenant`, `listMyTenants`, `setActiveTenant`, `acceptInvitation` |
| **pública** | Funciona sin sesión | 12: `getHealthz`, `getReadyz`, `signup`, `verifyEmail`, `resendVerification`, `login`, `forgotPassword`, `resetPassword`, `previewInvitation`, `acceptInvitationNew`, `getSetupStatus`, `runSetup` |

- Cada job registrado es **de empresa** (hoy `tenancy.send_invitation`) o **de sistema** (hoy los cuatro correos de identity y `identity.cleanup_auth`).
- La lista de operaciones sale del contrato y la de jobs del registro real de workers, nunca de una lista escrita a mano. Con Docker se comprueba además que el servidor no sirve ninguna ruta que no esté en el contrato.
- La comprobación se comprueba a sí misma: un caso falso sin declarar debe ser detectado.

### 5.2 Ataques a cada operación de empresa

| Caso | Respuesta exigida |
|---|---|
| Sin sesión | 401 |
| Con sesión y sin empresa activa | 403 `no_active_tenant` |
| `X-Omni-Tenant` con otra empresa | 409 `active_tenant_changed` y nada cambia |
| Id de un objeto de B (en ruta, consulta o cuerpo) | Mismo estado y mismo cuerpo que un id inexistente |
| `tenant_id` de B colado en el cuerpo y en la URL | Se rechaza, o el efecto queda en A; B no cambia |

"Mismo cuerpo" ignora los campos propios de cada petición (`instance`, `request_id`, `trace_id`).

**Operaciones de usuario y públicas:** cada una declara además si recibe una **referencia a una empresa** (su id, o un token que la lleva dentro). Las que la reciben traen su propio ataque; sin él, falla `make check`. Hoy: `setActiveTenant`, `previewInvitation`, `acceptInvitation`, `acceptInvitationNew`.

### 5.3 Datos de B
- B tiene textos marcados (nombre de la empresa, nombres y emails de sus miembros, emails invitados).
- Ninguna respuesta a A contiene un texto marcado ni un id de B que A no haya enviado en esa petición (el campo `instance` de un error repite la URL pedida).
- Tras todos los ataques, las filas de B (su fila de `tenants` y todas las de tablas con `tenant_id`) son idénticas a las de antes.

### 5.4 Base de datos
- Para **cada tabla con `tenant_id`** (descubiertas en el catálogo de PostgreSQL), con el usuario de la aplicación y la empresa A fijada (`tx.WithTenant`):
  - leer, cambiar y borrar filas de B afecta a 0 filas;
  - insertar una fila con la empresa B, o pasar una fila de A a B, es rechazado.
- Una tabla con `tenant_id` **sin filas de B** en los datos de prueba hace fallar la suite (sin filas, el ataque no prueba nada).
- La prueba de esquema existente (`internal/platform/tx`) suma dos reglas:
  1. Toda tabla sin `tenant_id` está en una **lista de tablas globales con su motivo** (hoy `users`, `auth_identities`, `sessions`, `auth_tokens`, `tenants`, `installation`, la de goose y las de River). Una entrada que ya no existe también falla.
  2. Toda referencia (`FOREIGN KEY`) entre dos tablas con `tenant_id` **incluye `tenant_id`**, para que la BD impida enlazar filas de empresas distintas. Hoy no hay ninguna: la regla protege las specs siguientes y se prueba con tablas falsas.

### 5.5 Valkey y jobs
- Toda clave guardada es un contador de rate limit (`rl:…`, que la librería guarda como `rate:rl:…`) o empieza por `t:<empresa>:`. Se revisan todas las claves después de ejercitar la API. No se crea capa de caché.
- Cada job de empresa prueba los dos desajustes de empresa, ambos **sin correo y sin cambios en la BD**:
  - la empresa con la que se encoló no es la de sus argumentos → **se cancela**, sin reintentos;
  - empresa y argumentos son de A pero el objeto es de B → termina **sin efectos** (A no puede verlo, igual que si estuviera borrado).

### 5.6 Casos de MULTITENANCY_SECURITY §9 que aún no se pueden probar

| Caso de §9 | Estado en esta spec | Lo añade |
|---|---|---|
| Leer un contacto de B adivinando su id | La regla general de 5.2 ya lo exigirá | 0007 `contacts` |
| Enviar un mensaje a una conversación de B | Igual | 0012 `messaging` |
| Descargar un adjunto de B | No hay adjuntos | 0012 `messaging` |
| Worker con empresa distinta de la de sus datos | **Cubierto** (5.5) | — |
| Referencia entre empresas rechazada por la BD | **Cubierto** (5.4, regla de esquema) | — |
| Claves de caché sin colisión | **Cubierto** (5.5) | — |
| Búsqueda vectorial de otra empresa | No hay IA (fuera del MVP) | La spec de IA (Fase 5+) |
| Búsqueda | No hay búsqueda | 0031 `search` |
| Exportaciones y analítica | No hay | 0032 `basic-reports` |
| Suscripciones de websocket | No hay tiempo real | 0013 `realtime-gateway` |

Esta tabla se copia en `docs/MULTITENANCY_SECURITY.md` §9 y cada spec la actualiza al añadir su caso.

### 5.7 Fallos reales
Lo que la suite encuentre se corrige en esta spec, con el cambio mínimo.

**Conocido ya (comprobado el 2026-12-07):** sin sesión, las operaciones de empresa responden **403 `no_active_tenant`**; el contrato declara **401**. No expone datos. Se corrige para responder 401.

## 6. Concurrencia e idempotencia

La spec no añade escrituras de producto. La prueba pequeña de H1 lanza a la vez peticiones de lectura y escritura de admins de A y de B contra el mismo pool de conexiones y comprueba que cada respuesta y cada fila pertenecen a su empresa. Verifica que el ajuste de empresa de una transacción no pasa a la siguiente que reutiliza la conexión.

Los tests usan bases de datos desechables y no dependen del orden entre sí.

## 7. Contratos

- **API:** sin operaciones ni esquemas nuevos. Solo cambia el comportamiento de 5.7, que pasa a cumplir el contrato ya publicado.
- **Eventos y realtime:** ninguno.

## 8. Datos

Sin migraciones, tablas ni columnas nuevas.

### Referencia Chatwoot y mejoras
| Concepto | Chatwoot (`c9204f1e84`) | omni | Por qué cambia |
|---|---|---|---|
| Barrera de aislamiento | Filtros en la aplicación, sin RLS | RLS probada tabla por tabla con el usuario de la aplicación | Un filtro olvidado no expone datos |
| Tablas sin empresa | ~30 sin `account_id` (p. ej. `inbox_members`) | Lista explícita de globales, cada una con motivo | Ninguna tabla queda sin empresa por descuido |
| Referencias entre empresas | 20 claves foráneas en total | FK entre tablas de empresa con `tenant_id` | La BD rechaza enlazar con otra empresa |
| Caché | Parte de las claves sin cuenta, confiando en ids globales | Contador o prefijo `t:<empresa>:` | Sin colisiones por construcción |
| Tests | Casos sueltos de "otra cuenta" | Suite común que obliga a declarar cada operación y job | Lo nuevo no llega sin prueba |

## 9. UX

Sin pantallas nuevas. Con la corrección de 5.7, una sesión caducada lleva directamente al login desde las pantallas de empresa; se verifica que el dashboard ya trata ese 401.

## 10. Observabilidad y auditoría

Sin métricas, logs ni spans nuevos.

## 11. Tests

La spec **es** de tests. Estructura:

| Ruta | Contenido |
|---|---|
| `tests/testkit/` | Ayudas comunes: API completa sobre una BD migrada, navegador con sesión, crear personas y empresas, Mailpit, Valkey (hoy en `internal/modules/tenancy/helpers_integration_test.go`) |
| `tests/isolation/` | El motor de la suite y un archivo de registro por módulo (`identity`, `tenancy`) |
| Junto a cada módulo | Sus tests de siempre; los casos propios de aislamiento de tenancy se quedan como extra |
| `internal/platform/tx` | La prueba de esquema, con las dos reglas nuevas |

`tests/` en la raíz es solo para lo transversal.

- **Unitarios (sin Docker, `make check`):** declaraciones completas y sin sobrantes; autocomprobación.
- **Integración (`make test-int`):** ataques a operaciones, tablas, jobs y claves; prueba paralela A/B; rutas frente a contrato.

## 12. Criterios de aceptación

- [x] Dada una operación nueva en el contrato sin declarar, cuando se ejecuta `make check` sin Docker, entonces falla y la nombra. Lo mismo con un job y con una declaración sobrante. — `declarations_test.go` (`EverythingIsDeclared`, `DetectsOmissions`)
- [x] Cada operación de empresa responde 401 sin sesión, 403 `no_active_tenant` sin empresa activa y 409 `active_tenant_changed` con `X-Omni-Tenant` de otra empresa. — `operations_integration_test.go` (`TenantOperations`); `tenancy/anonymous_integration_test.go`
- [x] Un id de B recibe la misma respuesta que un id inexistente en cada operación de empresa que recibe ids. — `TenantOperations`
- [x] Con el `tenant_id` de B colado en el cuerpo y en la URL de cada operación de empresa, B no cambia. — `TenantOperations`
- [x] Cada operación de usuario o pública que recibe una referencia a una empresa tiene su ataque; sin él `make check` falla. — `DetectsOmissions` (`noAttack`) y `references_integration_test.go`
- [x] Ninguna respuesta a A contiene textos marcados ni ids de B que A no haya enviado, y las filas de B quedan idénticas tras los ataques. — `TenantOperations`, `UserReadsShowNothingOfB`, `LeakDetector`, `CompanyReferences`
- [x] En cada tabla con `tenant_id`, A no puede leer, cambiar, borrar ni insertar filas de B; una tabla sin filas de B hace fallar la suite. — `tables_integration_test.go` (`TenantTables`)
- [x] La prueba de esquema falla, nombrando el objeto, ante una tabla sin `tenant_id` que no está en la lista de globales, y ante una FK entre tablas de empresa sin `tenant_id`. — `internal/platform/tx` (`GlobalTablesAreListedAndForeignKeysKeepTheTenant`)
- [x] Todas las claves de Valkey tras ejercitar la API empiezan por `rate:rl:` o `t:<empresa>:`. — `keys_integration_test.go` (`ValkeyKeys`, `BadKeys`)
- [x] Cada job de empresa con dos empresas distintas se cancela, y con un objeto de B termina sin efectos; en ambos casos sin correo ni cambios en la BD. — `jobs_integration_test.go` (`TenantJobs`)
- [x] Con admins de A y de B trabajando en paralelo, ninguno ve ni cambia datos del otro. — `parallel_integration_test.go` (`TwoCompaniesInParallel`)
- [x] `tests/testkit` es el único sitio de las ayudas comunes y `tests/isolation` tiene un archivo de registro por módulo. — `tests/testkit`, `tests/isolation/{platform,identity,tenancy}.go`
- [x] `make check` y `make test-int` en verde. — `make check`, `make test-int` (2026-12-07)

## 13. Rollout

- Sin feature flag ni migración.
- En el mismo PR de implementación se actualizan: `docs/MULTITENANCY_SECURITY.md` §9 (tabla de 5.6 y cómo declarar), `internal/CLAUDE.md` (sección Tests), `docs/plan/04_ESTRUCTURA_REPO_MODULAR.md` (árbol `tests/`), `specs/_template/spec.md` (§11 pide ampliar la suite) y la skill `/new-module` (crear el archivo de registro).

## 14. Clarificaciones

Puerta 1 (Diego aprobó las 11 recomendaciones, 2026-12-07):
- P: ¿Cómo se obliga a cubrir lo nuevo? → R: Cada operación se declara "de empresa", "de usuario" o "pública" y cada job "de empresa" o "de sistema"; si falta, falla `make check` sin Docker.
- P: ¿Qué se prueba en cada operación de empresa? → R: 401, 403 `no_active_tenant`, 409 `active_tenant_changed`, id de B igual que inexistente.
- P: ¿Cómo se detectan fugas? → R: Textos marcados en B, sin ids de B en respuestas a A y filas de B idénticas.
- P: ¿Y la base de datos? → R: Cada tabla con `tenant_id`; sin datos de B, falla.
- P: ¿Reglas de esquema nuevas? → R: Lista de globales con motivo y FK entre tablas de empresa con `tenant_id`.
- P: ¿Caché? → R: Claves `rl:` o `t:<empresa>:`; no se crea capa de caché.
- P: ¿Lo que aún no existe? → R: Sin código simulado; tabla "caso de §9 → spec".
- P: ¿Jobs? → R: Con empresa distinta de la de sus datos, se cancelan sin efectos.
- P: ¿Dónde viven los tests? → R: Ayudas en un paquete compartido, un registro por módulo, casos propios de tenancy como extra, prueba de esquema donde está. `tests/` en la raíz solo para lo transversal.
- P: ¿H1? → R: Una prueba pequeña con A y B en paralelo.
- P: ¿Qué queda fuera? → R: Roles, logs, carga y cambios de producto; un fallo real que encuentre la suite se corrige aquí.

Decididas por Claude al escribir (aprobadas en la puerta 2): el atacante es un admin; se comprueba además que no haya rutas fuera del contrato; la comprobación de declaraciones se prueba a sí misma.

### Clarificaciones (2026-12-07)
- P: ¿La suite cuela el `tenant_id` de B en el cuerpo y la URL? → R: Sí, en cada operación de empresa. (Diego, 2026-12-07)
- P: ¿Las operaciones de usuario o públicas que reciben una empresa traen su ataque? → R: Sí, obligatorio. (Diego, 2026-12-07)
- P: ¿Qué se exige a un job con la empresa equivocada? → R: "Cancelado" si las dos empresas del job difieren; "sin efectos" si el objeto es de otra empresa; sin cambiar el producto. (Diego, 2026-12-07)

## 15. Preguntas abiertas
Ninguna.
