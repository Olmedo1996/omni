---
name: clarify
description: Revisa una spec en borrador, detecta ambigüedades y huecos (tenant, concurrencia, errores, UX, límites) y hace al usuario hasta 5 preguntas con recomendación; anota las respuestas en la spec. Usar después de /spec y antes de /plan-feature.
argument-hint: <carpeta de la spec, p.ej. specs/0001-inbound-message>
disable-model-invocation: true
---
Spec: $ARGUMENTS

1. Lee `$ARGUMENTS/spec.md`, las ADR Accepted relacionadas y `docs/design/UX_PRINCIPLES.md` si hay UI.
2. Recorre esta lista y marca cada punto como cubierto / ambiguo / ausente:
   - Actores, permisos y tenant (¿quién puede, en qué tenant, qué ve otro tenant?)
   - Estados y transiciones (¿hay máquina de estados? ¿qué transiciones son ilegales?)
   - Concurrencia: dos agentes / dos webhooks / dos pestañas a la vez → qué gana y cómo lo garantiza PostgreSQL
   - Idempotencia y reintentos (clave de idempotencia, qué pasa al reintentar)
   - Errores y casos límite (proveedor caído, payload inválido, límites de tamaño, ventana de 24 h…)
   - Datos: nuevos campos, migración compatible, retención, datos personales
   - Eventos emitidos y efectos en tiempo real
   - UX: atajos, estados vacíos, carga, errores visibles, accesibilidad
   - Criterios de aceptación: ¿son verificables con un test?
3. Elige las **5 preguntas de mayor impacto** (las que cambiarían el diseño). Para cada una: contexto en una línea, 2–4 opciones, tu recomendación y por qué. Pregunta una a una.
4. Registra cada respuesta en la spec, en una sección `## Clarificaciones (AAAA-MM-DD)` (`- P: … → R: …`) y actualiza las secciones afectadas. Quita los `> PREGUNTA:` resueltos.
5. Termina con la lista de lo que sigue abierto. No escribas plan ni código.
