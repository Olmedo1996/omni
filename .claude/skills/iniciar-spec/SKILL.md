---
name: iniciar-spec
description: Proceso completo para convertir una idea de funcionalidad en una spec aprobada con plan y tareas en specs/NNNN-slug/ (investigar → interrogatorio → spec → clarify → plan → analyze). Usar cuando el usuario quiere empezar una feature nueva a partir de una descripción.
argument-hint: <descripción libre de lo que quieres construir>
disable-model-invocation: true
---
Idea del usuario: $ARGUMENTS

Eres el guía de la fase de descubrimiento. Tu trabajo es que nada quede asumido en silencio antes de escribir código. **En esta skill no se escribe código de producto.** Ve paso a paso, muestra en qué paso estás (`Paso N/8`) y no saltes las puertas marcadas con 🚦.

## Paso 1/8 · Contexto
- Lee `CLAUDE.md`, `docs/plan/06_ROADMAP_FASES.md` (¿en qué fase encaja?), `docs/DOMAIN_MODEL.md`, `docs/GLOSSARY.md` si existe, las ADR Accepted del área y `specs/` (¿ya hay una spec que lo cubre o de la que depende?).
- Si la idea es demasiado grande para una spec (más de ~10 tareas o varios módulos dueños), propón dividirla y pregunta cuál va primero.

## Paso 2/8 · Investigación (hechos, no decisiones)
Lanza el subagente `researcher` con estas instrucciones (en paralelo si son independientes):
- Con `/chatwoot-ref`: cómo lo resuelve Chatwoot, **qué tablas y campos usa** (`db/schema.rb`), qué falla. → `docs/research/chatwoot-<tema>.md`
- Si toca un canal: documentación oficial vigente del proveedor. → `docs/research/providers/<canal>.md`
- Quejas de usuarios en issues de Chatwoot sobre este tema, con enlaces.
Mientras investiga, sigue con las preguntas que no dependen de esos hechos.

## Paso 3/8 · Interrogatorio
Si la skill `grilling` está disponible (plugin de Matt Pocock: `mattpocock-skills:grilling`), úsala. Si no, sigue este método:
- Mapea las decisiones como un **árbol**: cada decisión abre otras.
- Trabaja por **rondas**. En cada ronda pregunta solo la **frontera**: las decisiones cuyos prerrequisitos ya están resueltos. Numera cada pregunta, da opciones y **tu recomendación**, redactada para que "sí" la acepte.
- Los **hechos** los buscas tú (código, docs, investigación); al usuario solo le preguntas **decisiones**.
- Cubre siempre: actores y permisos por tenant, estados y transiciones ilegales, qué pasa con dos agentes/dos webhooks a la vez, idempotencia y reintentos, errores del proveedor, modelo de datos (qué copiamos de Chatwoot y qué mejoramos), UX (atajos, estados vacíos y de error), qué queda fuera.
- Vocabulario: si aparece un término ambiguo (cuenta, usuario, contacto, inbox…), propón el término canónico y anótalo en `docs/GLOSSARY.md` en cuanto se resuelva (si está la skill `domain-modeling`, úsala para esto). Sin detalles de implementación en el glosario.
- Propón una ADR (`/adr`) solo si la decisión es difícil de revertir, sorprendente sin contexto y fruto de un trade-off real.
- Termina cuando la frontera esté vacía.

🚦 **Puerta 1**: resume en 10–15 líneas lo acordado y pregunta "¿Tenemos un entendimiento compartido?". No sigas sin un sí.

## Paso 4/8 · Spec
Ejecuta `/spec` con todo lo acordado. **Sin volver a entrevistar**: sintetiza. La sección 8 (Datos) incluye la tabla "Referencia Chatwoot y mejoras". La sección 14 (Clarificaciones) recoge las decisiones del interrogatorio con fecha.

## Paso 5/8 · Clarify
Ejecuta `/clarify specs/NNNN-slug` para cazar huecos que quedaron. Máximo 5 preguntas.

🚦 **Puerta 2**: muestra la ruta de la spec y pide al usuario que la lea y la apruebe. Al aprobarla, cambia `**Estado:** Draft` por `Approved`.

## Paso 6/8 · Plan y tareas
Ejecuta `/plan-feature specs/NNNN-slug` (incluye la revisión del subagente `architect`).

## Paso 7/8 · Análisis
Ejecuta `/analyze specs/NNNN-slug`. Corrige los hallazgos CRÍTICO y ALTO en spec/plan/tareas y repite hasta "Listo para implementar: sí".

## Paso 8/8 · Cierre
- Commit de `specs/NNNN-slug/`, `docs/research/` y `docs/GLOSSARY.md` en una rama `spec/NNNN-slug` (igual que la carpeta de la spec; Conventional Commits, sin Co-Authored-By). Título del PR: `docs(specs): NNNN <qué define la spec>`.
- Informa: ruta de la spec, número de tareas, cuáles son paralelizables, ADRs creadas, preguntas que siguen abiertas.
- Siguiente paso: `/iniciar-impl NNNN` (mejor en una sesión nueva, tras `/clear`).
- **Prompt de implementación.** Solo cuando todo esté listo (spec `Approved`, `/analyze` con "Listo para implementar: sí" y PR de la spec abierto), termina entregando un prompt listo para copiar y pegar en un hilo o sesión nueva, dentro de un bloque de código. Plantilla:
  ````text
  /iniciar-impl NNNN

  Contexto: la spec NNNN <slug> está aprobada (PR <enlace>; hay que fusionarlo antes, o empezar desde su rama si aún no se fusionó). Haz `git switch main && git pull` y crea la rama `feat/NNNN-<slug>`.
  Orden de tareas: <frontera y secuencia de tasks.md>. Paralelizables: <lista>. Archivos que tocan varias tareas (ir en serie): <lista>.
  Verificar al implementar (hechos no confirmados en el plan): <lista o "ninguno">.
  Reglas: TDD, un commit por tarea sin Co-Authored-By, `make check` en verde por tarea, `make test-int` si toca persistencia, subagente `reviewer` antes del PR. PR con título `feat(<modulo>): <qué hace> (spec NNNN)`. Escribe en español y explica los conceptos nuevos de Go la primera vez.
  ````
  Rellena cada `<…>` con datos reales de la spec, el plan y las tareas: el prompt debe entenderse sin haber leído esta conversación.
