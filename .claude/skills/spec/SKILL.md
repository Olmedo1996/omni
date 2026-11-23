---
name: spec
description: Crea una especificación de feature en specs/NNNN-slug/spec.md a partir de la plantilla. Usar cuando se pide especificar o definir una funcionalidad antes de implementarla.
argument-hint: <descripción de la feature>
disable-model-invocation: true
---
Feature a especificar: $ARGUMENTS

1. Busca el siguiente número libre en `specs/` (formato `NNNN-slug`, slug en inglés kebab-case).
2. Copia `specs/_template/spec.md` a `specs/NNNN-slug/spec.md`.
3. Lee los docs relevantes (`docs/`, `docs/plan/02_*`, `docs/research/`) y las ADR aceptadas.
4. Rellena la plantilla. Donde falte información de producto, NO inventes: haz hasta 5 preguntas concretas al usuario (con tu recomendación) y marca en el documento `> PREGUNTA:`.
5. Cubre obligatoriamente: tenant/permisos, concurrencia e idempotencia, eventos emitidos, cambios de contrato y de datos, tests (incluido el de aislamiento de tenant) y criterios de aceptación verificables.
6. No escribas código. Termina mostrando la ruta y las preguntas pendientes.
