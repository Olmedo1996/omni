# Tono del cliente y prioridad automática: cómo lo hacen Chatwoot y libredesk

Fecha: 2026-12-27. Solo comportamiento; no se copia código.

## Chatwoot (v4.21.0, parte comunitaria)
- La tabla de mensajes tiene una columna `sentiment` (jsonb, vacía por defecto) desde 2023. En la parte comunitaria nada la llena ni la muestra: las pantallas de ejemplo la traen vacía.
- No hay prioridad automática: la prioridad de una conversación la ponen las personas, las macros o las reglas (por palabras, canal, etc.).
- La parte de IA (Captain) es enterprise y no se lee.

## libredesk (fork pdf3rn)
- No lee el tono. La prioridad se cambia a mano o con reglas por condiciones del mensaje.
- Atajo `Alt + P` abre el selector de prioridad.

## Qué tomamos
- Nada que copiar: ninguno de los dos lo resuelve. Es una mejora propia sobre la base de IA de Omni (0040), con el mismo cuidado de costo, presupuesto y datos citados.
- De los dos: la prioridad la decide la persona cuando la toca; lo automático no pelea con ella.

## El informe (spec 0076, 2027-01-02)
- Chatwoot comunitario no tiene informe de sentimiento: la columna `sentiment` queda vacía y sus informes (conversaciones, agentes, bandejas, etiquetas, equipos, CSAT) no la usan. libredesk tampoco.
- Tomamos la forma de sus informes: cifras arriba, una tabla debajo y los mismos filtros de bandeja y equipo. El resto es propio.

