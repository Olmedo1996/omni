# Esquemas de eventos

JSON Schema versionado por evento (`message.created.v1.json`, ...). Envelope común: `id`, `type`, `version`, `occurred_at`, `tenant_id`, `aggregate`, `causation_id`, `correlation_id`, `data`.
Se generan tipos TypeScript y structs Go a partir de aquí. Nunca incluir secretos ni contenido sensible innecesario.
