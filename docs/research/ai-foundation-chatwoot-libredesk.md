# IA: cómo lo hacen Chatwoot y libredesk (base para la spec 0040)

> Investigación del 2026-12-24. Chatwoot @v4.21.0 solo en su parte abierta (`lib/captain`, `lib/llm`, `lib/integrations`, `config/llm.yml`); nada de `enterprise/`. libredesk del fork `pdf3rn/libredesk` @fcdd4a9 (AGPL: solo comportamiento y diseño, sin copiar código). Rutas citadas como `ruta @versión`.

## 1. Qué tiene cada uno

| Tema | Chatwoot @v4.21.0 (abierto) | libredesk fork @fcdd4a9 | omni hoy |
|---|---|---|---|
| Proveedor | Una clave de OpenAI por instalación (`CAPTAIN_OPEN_AI_API_KEY`, endpoint configurable) o por integración «OpenAI» de la cuenta (`app/models/integrations/hook.rb`) | Tabla `ai_providers`: un proveedor de texto y uno de embeddings por instalación, OpenAI o compatible por `base_url`, y DeepSeek aparte (`internal/ai/models/models.go`) | Nada |
| Modelo por función | `Llm::FeatureRouter` elige el modelo por función (`editor`, `assistant`, `copilot`, traducción, resumen…) con lista de modelos permitidos y uno por defecto en `config/llm.yml` | Un modelo por proveedor, para todo | — |
| Clave guardada | Texto en la configuración de la instalación o del hook | Cifrada con la clave de la app; la API la muestra enmascarada (`ProviderConfigView.HasAPIKey`) | Las credenciales de canales ya se cifran con `credcrypt` (ADR-0040) |
| Prompts | Plantillas Liquid fijas en el código (`lib/integrations/openai/openai_prompts/*.liquid`: reply, summary, improve, fix_spelling_grammar, tone_rewrite) | Tabla `ai_prompts` (título, clave, contenido) editable por el admin | — |
| Acciones del agente | Sugerir respuesta, resumir, reescribir (mejorar, corregir, tono), seguimiento (`lib/captain/*_service.rb`) | Reescribir con un prompt elegido, resumir, generar respuesta con herramientas, copiloto | — |
| Uso y costo | Tokens por llamada a la instrumentación (Langfuse, `llm_usage_details.rb`); el costo en dinero no se guarda en la base; la nube cobra «créditos» por modelo (`credit_multiplier`) | Tokens solo en el log (`openai.go`); sin costo ni límites | — |
| Límites | Solo los de la nube de Chatwoot (créditos) | Ninguno | — |
| IA ante un mensaje entrante | Captain (en `enterprise/`) responde como asistente; en la parte abierta, nada automático | `inbox_ai_fallbacks`: entrega a un asistente si nadie responde en N minutos; `aiagent` responde y deriva | Automatizaciones (0031) sin acción de IA |
| Clasificación | Etiquetas sugeridas en la parte de pago | Índice de etiquetas por embeddings (`tagindex.go`) para sugerir etiquetas | — |
| Embeddings | `text-embedding-3-small` para la búsqueda del centro de ayuda | Un proveedor de embeddings; índice en memoria cargado al arrancar (`embedding.go`) | — |

## 2. Errores frecuentes a evitar

- **Error sin lugar donde verlo:** en Chatwoot, el fallo de una llamada vuelve solo a quien la pidió, con el mensaje del proveedor (`rescue` en `lib/captain/base_task_service.rb`); nada le queda al admin para ver que la clave venció o se quedó sin saldo. omni guarda el último error por proveedor (un código, sin contenido) y lo muestra en Ajustes.
- **Costo invisible:** ni Chatwoot abierto ni libredesk dicen cuánto se gastó. omni guarda cada llamada con sus tokens y su costo calculado con el precio del modelo, y corta al llegar al presupuesto del mes.
- **Un modelo para todo:** libredesk usa el mismo modelo para resumir y para responder. omni deja elegir el modelo por función, como el router de Chatwoot, pero con los proveedores que configura cada empresa.
- **Prompts fijos:** Chatwoot no deja cambiar el tono de sus prompts sin tocar el código. omni trae prompts por defecto que el admin puede editar y volver al original.
- **Formato roto al reescribir:** libredesk le pide al modelo que conserve HTML y aun así lo pierde a veces (`rewriteFraming` en `ai.go`). omni trabaja con el Markdown limitado de la spec 0039, que el modelo maneja mejor, y el servidor ya convierte por canal.
- **Llamadas largas dentro de la petición:** si el proveedor tarda, la petición del navegador se queda colgada. omni pone un tiempo máximo por llamada y la clasificación automática va por un job, nunca dentro de la transacción del mensaje.
- **Contenido en los logs:** libredesk escribe en `debug` el modelo y los tokens; está bien, pero algunos clientes escriben el prompt completo. omni nunca registra ni prompts ni respuestas.

## 3. Proveedores que pidió Diego

OpenAI y DeepSeek de forma explícita, y «todos los que mencionas». Casi todos exponen la API de chat de OpenAI (`/v1/chat/completions`), así que un solo cliente compatible cubre: OpenAI, DeepSeek, Groq, Mistral, OpenRouter, Together, Google Gemini (endpoint compatible), y modelos locales con Ollama o LM Studio. Anthropic tiene su propia API de mensajes: se agrega como segundo cliente. Embeddings: OpenAI, Mistral, Gemini y Ollama los tienen; DeepSeek y Groq no.

## 4. Conclusión para la spec
1. Proveedores por empresa, con su clave cifrada, de un tipo conocido o «compatible con OpenAI» con su dirección.
2. Modelos por función (reescribir, resumir, sugerir respuesta, clasificar, embeddings) con precio por millón de tokens editable.
3. Registro de uso por llamada (tokens, costo, función, quién) y presupuesto mensual con corte.
4. Prompts por defecto editables.
5. Acciones en el cuadro de respuesta y en el panel, y una acción de automatización «Clasificar con IA» para el momento en que llega un mensaje.
6. Embeddings y base de conocimiento quedan para la spec 0041; el copiloto y el asistente que responde solo, después.
