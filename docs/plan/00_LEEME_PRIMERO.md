# Plan de desarrollo: plataforma omnicanal de atención al cliente

> Versión 0.2 · 23/11/2026 · Complementa (no reemplaza) la documentación de `docs/`.

## Qué es este plan

Tus documentos en `docs/` describen **qué** quieres construir y con **qué principios**. Este plan responde a la pregunta que te frena: **por dónde empiezo, en qué orden, y cómo trabajo con Claude Code para que no se me desordene**.

En una frase: vas a construir un "Chatwoot mejorado" en **Go (backend hexagonal, monolito modular)** + **Vite/React (frontend por features)**, con una **UX propia centrada en la productividad del agente**, poniendo desde el primer día la fiabilidad de mensajes (sin duplicados, sin carreras, con orden) en el centro, y preparado para que otra persona pueda trabajar en otro módulo sin bloquearte.

## Cómo leerlo (en orden)

| # | Documento | Para qué sirve |
|---|---|---|
| 01 | [Consolidación y preguntas abiertas](01_CONSOLIDACION_Y_PREGUNTAS.md) | Tus ideas ordenadas + lo que falta decidir |
| 02 | [Problemas de Chatwoot y cómo resolverlos](02_PROBLEMAS_CHATWOOT_Y_SOLUCIONES.md) | Duplicados, race conditions, lock, asignación, reglas: con SQL y diseño concreto |
| 03 | [Arquitectura, escala, resiliencia y seguridad](03_ARQUITECTURA_ESCALA_SEGURIDAD.md) | Millones de mensajes, concurrencia, eficiencia, seguridad back/front, performance, y dónde discrepo de tus docs |
| 04 | [Estructura del repositorio modular](04_ESTRUCTURA_REPO_MODULAR.md) | Carpetas exactas de backend y frontend, reglas de dependencias, trabajo en paralelo |
| 05 | [Guía práctica de Claude Code](05_GUIA_CLAUDE_CODE.md) | Paso a paso: instalar, CLAUDE.md, subagentes, skills, hooks, MCP, flujo de trabajo, git |
| 06 | [Roadmap por fases](06_ROADMAP_FASES.md) | Fase 0 (preparación) → MVP → escala, con criterios de salida |
| ADR | [docs/adr/](../adr/README.md) | Decisiones de arquitectura (0001–0032) |

## Los 10 primeros pasos (si solo lees esto)

1. **Revisa las decisiones** de [01 §0](01_CONSOLIDACION_Y_PREGUNTAS.md#0-decisiones-tomadas-23112026) y confirma las pendientes (licencia, ADR-0029, ADR-0030).
2. **Instala el entorno** con `scripts/setup/<tu-sistema>`, luego `bash scripts/bootstrap.sh` y `make doctor`: [05 §1](05_GUIA_CLAUDE_CODE.md#1-instalar-el-entorno).
3. **Sube este repo a GitHub** (ya trae commit inicial): [05 §2](05_GUIA_CLAUDE_CODE.md#2-subir-el-repositorio-a-github).
4. **Haz el inventario funcional** de Chatwoot (qué hace) y de las referencias de UX (cómo se siente) con el subagente `researcher`. No código todavía: [06 Fase 0](06_ROADMAP_FASES.md#fase-0--preparación-2-a-4-semanas).
5. **Revisa las ADR "Proposed"** en [docs/adr/](../adr/README.md) y pásalas a "Accepted" (o cámbialas).
6. **Escribe la spec del MVP** y la primera spec de feature ("recibir un mensaje y verlo en la bandeja") con la plantilla del kit.
7. **Diseña wireframes** de las 3 pantallas núcleo (bandeja, conversación, ajustes de inbox) siguiendo `docs/design/UX_PRINCIPLES.md`.
8. **Walking skeleton**: un login, un tenant, un endpoint, una pantalla, CI en verde, Docker Compose. Fin de Fase 0.
9. **Construye el núcleo de mensajería fiable** con un *canal simulador* antes de cualquier proveedor real (Fase 1–2).
10. **Un ciclo por tarea**: plan → implementar → test → review → PR pequeño. Siempre.

## Principios del plan (los que más importan)

- **La fiabilidad no es una fase posterior.** Idempotencia, orden y outbox se construyen con el primer mensaje, no "en la fase 3".
- **Spec antes que código, contrato antes que pantalla.** El contrato OpenAPI es lo que permite que backend y frontend avancen en paralelo.
- **Pocas piezas de infraestructura**: PostgreSQL + Redis + S3. Colas sobre PostgreSQL (River). Nada de Kafka/Kubernetes hasta medir.
- **Medir pronto.** Pruebas de carga pequeñas desde la Fase 2, no solo en la "fase de hardening".
- **Claude Code es tu equipo, tú eres el arquitecto.** Tareas pequeñas, contexto limpio, revisión siempre.
