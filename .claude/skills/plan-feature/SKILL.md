---
name: plan-feature
description: Genera plan.md y tasks.md para una spec aprobada, con tareas pequeñas, módulo dueño, archivos afectados y tests. Usar tras aprobar una spec.
argument-hint: <carpeta de la spec, p.ej. specs/0001-inbound-message>
disable-model-invocation: true
---
Spec: $ARGUMENTS

1. Lee `$ARGUMENTS/spec.md` completa y las ADR aceptadas. Si la spec tiene `> PREGUNTA:` sin resolver, detente y pregunta.
2. Inspecciona el código actual de los módulos implicados.
3. Escribe `$ARGUMENTS/plan.md`: enfoque técnico, cambios de contrato (OpenAPI/eventos), migraciones, consultas, flujo de transacciones y jobs, riesgos de concurrencia y cómo se resuelven, plan de tests.
4. Escribe `$ARGUMENTS/tasks.md` con tareas numeradas, cada una revisable en un PR (< ~400 líneas):
   ```
   ## T1 · <título>  [estado: todo]
   - Módulo dueño: …
   - Depende de: …
   - Archivos probables: …
   - Criterios de aceptación: …
   - Tests a ejecutar: …
   - ¿Cambia contrato / migración / ADR?: …
   - Paralelizable con: …
   ```
   Orden típico: contrato → migración → dominio → caso de uso → adapter → handler → frontend (contra mocks) → E2E.
5. Pide al subagente `architect` que revise el plan e incorpora sus correcciones.
6. Resume las tareas y cuáles se pueden hacer en paralelo (worktrees).
