# 0040 · Base de IA: proveedores, uso y costo, prompts y acciones del agente

**Estado:** Approved · **Módulo dueño:** `ai` (nuevo); cambios pequeños en `conversations` (acciones del agente) y `automations` (acción «Clasificar con IA») · **Fecha:** 2026-12-24

## 1. Problema
omni no tiene IA. Diego pidió (2026-12-24) proveedores con clave propia (OpenAI, DeepSeek y los demás), prompts, límites, cuánto se gastó en dinero por proveedor, embeddings, clasificación, respuestas sugeridas, resúmenes, y que la IA pueda actuar cuando llega un mensaje. Chatwoot abierto usa una sola clave de OpenAI por instalación y no muestra el costo; libredesk permite un proveedor compatible con OpenAI y DeepSeek, pero sin uso, costo ni límites ([investigación](../../docs/research/ai-foundation-chatwoot-libredesk.md)).

## 2. Objetivos / No objetivos

### Objetivos
1. **Proveedores por empresa:** OpenAI, DeepSeek, Anthropic, Google Gemini, Groq, Mistral, OpenRouter, Ollama y «compatible con OpenAI» (cualquier dirección). Clave cifrada, botón **Probar**, último error visible.
2. **Modelos por función:** reescribir, resumir, sugerir respuesta, clasificar y embeddings; cada función usa un modelo de un proveedor. Cada modelo tiene su precio por millón de tokens (entrada y salida, en USD).
3. **Uso y costo:** cada llamada queda registrada con proveedor, modelo, función, persona, tokens y costo. Pantalla de uso por mes, con totales por proveedor, modelo, función y persona.
4. **Límites:** presupuesto mensual de la empresa en USD (al llegar, la IA se pausa hasta el mes siguiente o hasta que lo suba un admin), aviso al 80 %, y un tope diario de llamadas por persona.
5. **Prompts:** uno por defecto para cada acción, editable por el admin y con «Volver al original».
6. **Acciones del agente:** en el cuadro de respuesta, mejorar, corregir, cambiar el tono (más amable, más formal) y acortar el borrador, y **Sugerir respuesta**; en la conversación, **Resumir** (con opción de guardarlo como nota). Nada se envía solo: la persona ve el resultado y decide.
7. **IA ante un mensaje entrante:** acción de automatización «Clasificar con IA», que elige etiquetas entre las existentes de la empresa y una prioridad. Las reglas de la spec 0031 deciden cuándo actúa (al crearse la conversación, con cada mensaje, con condiciones de bandeja y horario).

### No objetivos
- Base de conocimiento, embeddings guardados y búsqueda por significado (spec 0041; aquí solo se elige el modelo de embeddings y se prueba).
- Copiloto con conversación propia, asistente que responde solo al cliente, herramientas HTTP (después de 0041).
- Traducción, transcripción de audio, imágenes como entrada.
- Facturar a terceros: el costo es el que el proveedor le cobra a la empresa, calculado con los precios que carga el admin.

## 3. Actores, tenant y permisos
- **Admin** de la empresa: proveedores, modelos y precios, presupuesto y topes, prompts, pantalla de uso. Permiso nuevo `ai.manage` (solo admin).
- **Cualquier miembro** que puede escribir en la conversación: acciones del agente. No hay un permiso `ai.use` aparte: usar la IA en una conversación es lo mismo que poder responder en ella. Sin acceso a la conversación, 404 como hoy.
- Una **automatización** usa la IA a nombre de la empresa: su uso queda sin persona, con la regla.
- Todo dato (proveedores, modelos, prompts, uso) lleva `tenant_id`; la clave de una empresa nunca sirve a otra.

## 4. Flujos

### Principal
1. El admin abre **Ajustes → IA**, agrega «OpenAI» con su clave y pulsa **Probar**: omni pide la lista de modelos al proveedor y marca el proveedor como funcionando.
2. En **Modelos**, agrega `gpt-4.1-mini` con su precio (entrada y salida por millón) y lo elige para reescribir, resumir, sugerir y clasificar. Agrega DeepSeek y elige `deepseek-chat` para resumir.
3. Pone un presupuesto de 20 USD al mes.
4. Un agente escribe un borrador, abre **IA → Más amable** y ve el texto propuesto junto al suyo: **Reemplazar**, **Insertar debajo** o **Descartar**. Ctrl+Z vuelve al borrador anterior.
5. En una conversación larga pulsa **Resumir**: aparece un resumen en el panel, con **Guardar como nota**.
6. **Sugerir respuesta** lee los últimos mensajes y pone una propuesta en el cuadro, que el agente edita antes de enviar.
7. El admin crea una regla «Al crearse la conversación → Clasificar con IA»: cada conversación nueva recibe etiquetas y prioridad; el hilo lo muestra como actividad de la regla.
8. En **Ajustes → IA → Uso** ve lo gastado este mes, por proveedor y por función.

### Alternativos y de fallo
- **Sin proveedor o sin modelo para una función:** la acción no aparece; el admin ve qué falta en Ajustes.
- **Clave rechazada, sin saldo o modelo inexistente:** el agente ve «La IA no respondió: la clave del proveedor no es válida» (o el motivo); el proveedor queda marcado con el error y la hora. No se cobra nada.
- **Tiempo agotado (30 s):** error claro, sin registro de costo; se puede reintentar.
- **Presupuesto alcanzado:** las acciones dicen «Se alcanzó el presupuesto de IA del mes» y las reglas omiten el paso (queda en la actividad de la regla como omitido).
- **Tope diario de la persona:** «Llegaste al límite de IA de hoy».
- **Respuesta de clasificación inválida** (etiqueta inexistente, JSON roto): se ignora lo inválido y se aplica el resto; si no queda nada, no se toca la conversación.
- **Proveedor local (Ollama) en la red privada:** rechazado salvo `AI_ALLOW_PRIVATE_NETWORK=true`, como OIDC y correo.

## 5. Reglas de negocio e invariantes
- Una clave se guarda cifrada (`credcrypt`, ADR-0040) y nunca vuelve a la API: solo «tiene clave» y sus 4 últimos caracteres.
- Cada función tiene a lo sumo un modelo elegido; un modelo pertenece a un proveedor de la misma empresa. Borrar un proveedor deja sus funciones sin modelo, y el uso histórico se conserva con su nombre.
- El costo de una llamada = tokens de entrada × precio de entrada + tokens de salida × precio de salida, con el precio vigente al hacer la llamada (se guarda en la fila de uso). Si el proveedor no informa tokens, se estiman por caracteres (÷ 4) y la fila queda marcada como estimada.
- El presupuesto se mide en el mes calendario de la zona horaria de la empresa. Puede pasarse como mucho por las llamadas que estaban en curso cuando se alcanzó.
- Lo que se manda al proveedor: el prompt, los últimos 40 mensajes de la conversación (sin notas salvo en el resumen, sin adjuntos; como mucho 12 000 caracteres, recortando por los más viejos), el nombre de pila del contacto y el canal. Nunca correos, teléfonos ni atributos personalizados.
- Ni prompts ni respuestas se escriben en logs ni en la tabla de uso: solo números y códigos.
- Las acciones del agente nunca envían un mensaje: el resultado va al cuadro de respuesta o al panel.
- «Clasificar con IA» solo elige etiquetas que ya existen en la empresa (como mucho 3) y una prioridad de la lista; no crea etiquetas.

## 6. Concurrencia e idempotencia
- Las llamadas al proveedor nunca van dentro de una transacción de base de datos: se lee lo necesario, se llama, y se guarda el uso en una transacción aparte.
- La fila de uso tiene una clave de idempotencia (`request_id` de la acción o id del job de River): un reintento no cuenta dos veces.
- «Clasificar con IA» corre en un job de River encolado con `InsertTx` en la misma transacción que evalúa la regla. El job toma la conversación con su `version` al aplicar: si cambió de etiquetas en el medio, se suman las nuevas sin borrar las del agente.
- El presupuesto se comprueba con una suma del mes antes de cada llamada; dos llamadas a la vez pueden pasarlo por su propio costo (regla de §5), nunca más.
- El tope diario por persona usa la misma suma por día; no hay contadores en memoria ni en Valkey.
- Editar un proveedor o un modelo usa `version` (409 si cambió).

## 7. Contratos
- `GET/POST /api/v1/ai/providers`, `PATCH/DELETE /api/v1/ai/providers/{id}`, `POST /api/v1/ai/providers/{id}/test` (`ai.manage`).
- `GET/POST /api/v1/ai/models`, `PATCH/DELETE /api/v1/ai/models/{id}` (nombre del modelo, precios).
- `GET/PUT /api/v1/ai/settings`: modelo por función, presupuesto mensual, tope diario por persona, encendido general.
- `GET /api/v1/ai/prompts`, `PUT /api/v1/ai/prompts/{key}`, `DELETE /api/v1/ai/prompts/{key}` (vuelve al original).
- `GET /api/v1/ai/usage?month=YYYY-MM&group=provider|model|feature|user` y `GET /api/v1/ai/usage/summary` (lo gastado del mes y el presupuesto, también para agentes: para saber si la IA está disponible).
- `POST /api/v1/conversations/{id}/ai/rewrite` `{text, style, request_id}` → `{text}`; `POST .../ai/reply` → `{text}`; `POST .../ai/summary` → `{text}` (quien puede escribir en la conversación).
- `POST /api/v1/ai/models/{id}/test`: una llamada mínima con el modelo (cuenta como uso de la función `test`, fuera del presupuesto y del tope).
- Errores: `422 ai_not_configured` (la función no tiene modelo), `402 ai_budget_reached`, `429 ai_daily_limit`, `424 ai_provider_error` con `meta.reason` (`invalid_key`, `quota`, `model_not_found`, `rate_limited`, `timeout`, `bad_response`, `unavailable`, `private_network`), y `422 ai_disabled` con la IA apagada.
- Automatizaciones: acción nueva `ai_classify` sin parámetros.
- Realtime: `ai.usage.changed` a los admins cuando cruza el 80 % y el 100 %.

## 8. Datos
- `ai_providers`: `id, tenant_id, kind, name, base_url, api_key_enc, api_key_key_id, api_key_last4, last_error, last_error_at, last_ok_at, version, created_at, updated_at`. `UNIQUE (tenant_id, name)`.
- `ai_models`: `id, tenant_id, provider_id, model, purpose ('chat'|'embedding'), input_price_per_mtok, output_price_per_mtok numeric(12,6), version`. `UNIQUE (tenant_id, provider_id, model, purpose)`.
- `ai_settings`: una fila por empresa: `enabled, rewrite_model_id, summary_model_id, reply_model_id, classify_model_id, embedding_model_id, monthly_budget_usd numeric(12,2) NULL, daily_calls_per_user int, version`.
- `ai_prompts`: `tenant_id, key, content, updated_by, updated_at` (solo las editadas; las demás salen del código).
- `ai_usage`: `id, tenant_id, created_at, feature, provider_id NULL, provider_name, model, user_id NULL, rule_id NULL, conversation_id NULL, input_tokens, output_tokens, estimated bool, cost_usd numeric(14,8), result ('ok'|error code), idempotency_key UNIQUE (tenant_id, idempotency_key)`. Índice `(tenant_id, created_at)` y `(tenant_id, user_id, created_at)`. Se guarda 13 meses.
- RLS en todas las tablas, como el resto.

### Referencia Chatwoot y mejoras
| Concepto | Chatwoot @v4.21.0 | omni | Por qué cambia |
|---|---|---|---|
| Clave | Una por instalación o por hook de cuenta, en texto | Varias por empresa, cifradas | Cada empresa paga su uso y elige proveedor |
| Modelo por función | `config/llm.yml` y `Llm::FeatureRouter` | `ai_settings` por empresa | El admin elige entre los modelos de sus propios proveedores |
| Uso | Tokens a Langfuse (`llm_usage_details.rb`) | `ai_usage` con costo en USD | Diego quiere ver cuánto se gasta por proveedor |
| Prompts | Liquid fijo (`openai_prompts/`) | Por defecto en el código, editables | Tono y reglas propias de cada empresa |
| IA ante un mensaje | Captain (de pago) | Acción de automatización | Usa las reglas que ya existen: cuándo, en qué bandeja, en qué horario |

## 9. UX
- **Ajustes → IA**, con pestañas **Proveedores**, **Modelos**, **Funciones y límites**, **Prompts** y **Uso**. Proveedor: tipo, nombre, clave (campo de contraseña, nunca se muestra), dirección para los compatibles y Ollama, **Probar**, estado («Funciona», «Error: clave no válida · hace 5 min»).
- **Modelos:** tabla con modelo, proveedor, uso (texto o embeddings), precio de entrada y salida por millón, y en qué funciones se usa.
- **Funciones y límites:** un selector por función, presupuesto del mes con barra de lo gastado, tope diario por persona, interruptor general.
- **Uso:** mes, total en USD, barras por proveedor y por función, tabla por persona y por modelo.
- **Cuadro de respuesta:** botón **IA** (icono de destellos) en la barra, con Mejorar, Corregir, Más amable, Más formal, Más corto (con borrador) y Sugerir respuesta (sin borrador también). Mientras espera, el botón muestra un indicador y se puede cancelar. El resultado aparece encima del cuadro con **Reemplazar**, **Insertar debajo** y **Descartar**.
- **Cabecera de la conversación:** **Resumir**; el resumen aparece como tarjeta arriba del panel con **Copiar** y **Guardar como nota**.
- **Automatizaciones:** acción «Clasificar con IA», con un texto que dice qué hace y que usa el modelo de clasificar.
- Todo el texto en es/en; las pantallas de ajustes cargan a demanda (no suman a la carga inicial).

## 10. Observabilidad y auditoría
- Métricas: `omni.ai.calls{feature,provider_kind,result}`, `omni.ai.tokens{feature,direction}`, `omni.ai.latency` (histograma).
- Logs: proveedor, modelo, función, resultado y duración; nunca prompt, respuesta ni clave.
- Auditoría: crear, editar, borrar y probar proveedores; cambiar presupuesto, modelos y prompts.

## 11. Tests
- **Unitarios:** costo por tokens y precio, estimación sin tokens, mes en la zona horaria, recorte del contexto, lectura de la clasificación (etiquetas inexistentes, JSON roto), errores del proveedor a códigos.
- **Integración** con un proveedor falso compatible con OpenAI (`cmd/fakeai`, `make ai-fake`) y otro con la API de Anthropic: reescribir, resumir, sugerir, clasificar por regla, uso y costo registrados, presupuesto que corta, tope diario, clave rechazada, tiempo agotado.
- **Idempotencia:** el mismo job de clasificación dos veces cuenta una vez.
- **Aislamiento:** proveedores, modelos, prompts y uso de otra empresa no se ven ni se usan; la clave de otra empresa nunca sale.
- **E2E:** el admin agrega el proveedor falso, elige modelos, un agente reescribe un borrador y resume; la pantalla de uso muestra el costo.

## 12. Criterios de aceptación
- [ ] Dado un proveedor con la clave rechazada, cuando un agente reescribe, entonces ve el motivo y el admin ve el error en el proveedor; no se registra costo.
- [ ] Dado un precio de 0,40 USD de entrada y 1,60 de salida por millón, cuando una llamada usa 1000 y 500 tokens, entonces su costo es 0,0012 USD.
- [ ] Dado un presupuesto de 1 USD ya gastado, cuando un agente pide un resumen, entonces recibe «Se alcanzó el presupuesto de IA del mes».
- [ ] Dada una regla «Clasificar con IA» al crearse la conversación, cuando llega una nueva, entonces recibe etiquetas existentes y una prioridad, y el hilo lo muestra como actividad de la regla.
- [ ] Dada una clave guardada, la API nunca la devuelve.

## 13. Rollout
- Migración con las tablas nuevas; sin datos por defecto: la IA está apagada hasta que un admin agrega un proveedor.
- Variables nuevas: `AI_ALLOW_PRIVATE_NETWORK` (por defecto `false`), `AI_TIMEOUT` (por defecto 30 s).
- Se implementa en dos PR: base (proveedores, modelos, ajustes, uso, prompts, acciones del agente) y clasificación por regla.

## 14. Clarificaciones
- P: ¿Quién aprueba las recomendaciones? → R: Diego pidió que las revise y apruebe yo y siga a desarrollo (2026-12-24). Revisadas el mismo día:
  1. Proveedores: por empresa, no por instalación. Tipos: OpenAI, DeepSeek, Anthropic, Gemini, Groq, Mistral, OpenRouter, Ollama y compatible con OpenAI. Un cliente compatible con OpenAI para todos menos Anthropic, que tiene el suyo.
  2. Precios: los carga el admin al agregar un modelo, en USD por millón de tokens. **Ajustada:** omni no trae precios de fábrica, porque cambian seguido y un precio viejo daría un costo equivocado; un modelo sin precio cuenta 0 y la pantalla lo avisa.
  3. Presupuesto: mensual por empresa en USD, con aviso al 80 % y corte al 100 %; opcional (sin presupuesto, sin corte).
  4. Tope por persona: 200 llamadas por día por defecto, editable; 0 apaga el tope.
  5. Contexto que se manda: últimos 40 mensajes y 12 000 caracteres, sin adjuntos ni datos de contacto salvo el nombre de pila. **Ajustada:** las notas internas solo van en el resumen, porque una sugerencia de respuesta basada en una nota podría repetirle al cliente algo interno.
  6. Prompts: por defecto en el código, editables por empresa.
  7. IA ante un mensaje entrante: como acción de automatización, no como interruptor aparte, para reusar condiciones y horarios de la spec 0031.
  8. Embeddings: solo configuración y prueba en esta spec; su uso llega con la base de conocimiento (0041).

- P: ¿Qué cambió al implementar? → R: (2026-12-24)
  1. No hay permiso `ai.use`: alcanza con poder escribir en la conversación.
  2. El error del proveedor es 424 y no 502, porque un 5xx esconde el motivo que el agente necesita ver.
  3. Se agrega «Probar» por modelo, además de por proveedor, para confirmar el nombre del modelo y el precio con una llamada mínima.
  4. El tope diario cuenta solo las llamadas que salieron bien; las fallidas se registran sin costo.
  5. «Clasificar con IA» (segundo PR): la regla deja el paso «en curso» en su historial y encola el job en su misma transacción; el job escribe el resultado final (hecho, ya estaba así u omitido con su motivo: sin modelo, IA apagada, presupuesto, falla del proveedor o nada útil). Elige entre las 100 etiquetas más usadas de la empresa. Prioridad «none» no cambia la que tenga la conversación. Una falla del proveedor no se reintenta, para no pagar dos veces.

## 15. Preguntas abiertas
Ninguna.
