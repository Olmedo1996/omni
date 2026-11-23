---
name: adr
description: Crea un Architecture Decision Record en docs/adr/. Usar cuando hay que tomar o cambiar una decisión estructural (tecnología, patrón, límite de módulo).
argument-hint: <título de la decisión>
disable-model-invocation: true
---
Decisión: $ARGUMENTS

1. Busca el siguiente número en `docs/adr/` (formato `NNNN-slug.md`). Revisa `docs/DECISIONS.md` y las ADR existentes para no duplicar ni contradecir sin decirlo.
2. Copia `docs/adr/_template.md` y rellena: Contexto, Decisión, Alternativas consideradas (mín. 2, con pros/contras), Consecuencias (positivas, negativas, riesgos), Cómo se verifica, Estado: Proposed.
3. Si la decisión depende de versiones o capacidades de librerías, verifica con documentación oficial (Context7 o web) y cita la fuente.
4. Si sustituye a otra ADR, enlázalas en ambos sentidos.
5. Muestra un resumen y pregunta al usuario si la marca como Accepted.
