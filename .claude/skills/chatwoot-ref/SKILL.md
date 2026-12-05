---
name: chatwoot-ref
description: Consulta el código fuente local de Chatwoot (carpeta hermana, CHATWOOT_REF_DIR) para entender cómo se comporta una funcionalidad y qué problemas tiene, antes de escribir una spec o diseñar un canal. Solo lectura; nunca porta código.
argument-hint: <funcionalidad, p.ej. "deduplicación de webhooks de WhatsApp">
---
Funcionalidad a estudiar: $ARGUMENTS

## 0. Localiza la referencia
- La ruta está en la variable `CHATWOOT_REF_DIR` (la escribe `scripts/reference/chatwoot.sh` en `.claude/settings.local.json`) o en `CLAUDE.local.md`. Compruébala con `echo $CHATWOOT_REF_DIR`.
- Si no existe, para y pide al usuario: `bash scripts/reference/chatwoot.sh` y reiniciar Claude Code. No la descargues tú.
- Anota la versión: `git -C "$CHATWOOT_REF_DIR" describe --tags`.

## 1. Mapa rápido (Rails)
| Qué buscas | Dónde |
|---|---|
| Modelo de datos | `db/schema.rb`, `app/models/` (`channel/*.rb` = un modelo por canal) |
| Entrada de webhooks | `app/controllers/webhooks/*_controller.rb` → `app/jobs/webhooks/` → `app/services/<canal>/incoming_message_*` |
| Envío saliente | `app/services/<canal>/send_on_<canal>_service.rb`, `app/jobs/send_reply_job.rb` |
| Creación de mensajes/conversaciones | `app/builders/` (`messages/message_builder.rb`, `conversation_builder.rb`, `contact_inbox_builder.rb`) |
| Eventos internos y efectos | `app/dispatchers/`, `app/listeners/` |
| Asignación automática | `app/services/auto_assignment/`, `app/jobs/auto_assignment/` |
| Automatizaciones | `app/services/automation_rules/`, `app/listeners/automation_rule_listener.rb` |
| Permisos | `app/policies/` |
| API pública | `swagger/` |
| Frontend (Vue) | `app/javascript/dashboard/`, widget en `app/javascript/widget/` |

## 2. Reglas (obligatorias)
- **Comportamiento, no código.** Describe qué hace y por qué, en tus palabras. No copies código, nombres de clases internas, SQL ni textos de UI al repo de omni.
- **Nunca leas ni cites `enterprise/`**: tiene otra licencia (ver `enterprise/LICENSE`). El resto es MIT, pero aun así no portamos código.
- Cada afirmación lleva `ruta:línea` + versión del tag, para poder verificarla.
- Busca específicamente los fallos que queremos evitar (ver `docs/plan/02_PROBLEMAS_CHATWOOT_Y_SOLUCIONES.md`): locks en Redis en lugar de constraints (p. ej. `message_dedup_lock`), find-or-create sin unique constraint, callbacks con efectos secundarios, jobs no idempotentes, orden por `created_at`.
- No edites nada en `CHATWOOT_REF_DIR` (los permisos lo bloquean).

## 3. Entrega
Escribe o amplía `docs/research/chatwoot-<tema>.md` con:
1. Flujo observable (pasos del usuario y del sistema).
2. Modelo de datos implicado (tablas/campos relevantes, descritos).
3. Garantías y fallos: qué protege y qué no (carreras, duplicados, orden), con referencias.
4. Qué haremos distinto en omni y qué ADR/spec lo cubre.
5. Preguntas abiertas.
Separa **Hechos verificados (ruta:línea @ tag)** de **Suposiciones**. Devuelve un resumen de máx. 15 líneas.
