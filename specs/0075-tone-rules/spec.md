# 0075 · Reglas por el tono del cliente

**Estado:** Approved · **Módulo dueño:** automations (el evento y la condición); conversations (cuándo cambia) · **Depende de:** 0031, 0058 · **Fecha:** 2027-01-02

## 1. Problema
La spec 0058 lee el tono del cliente y sube la prioridad, pero la empresa no puede hacer nada más con esa
lectura: no puede mandar a los clientes molestos al equipo de retención, etiquetarlos o avisar con una nota.
Era la segunda parte pendiente de la 0058 y un punto del roadmap que Diego pidió seguir (2027-01-02). La
[investigación](../../docs/research/chatwoot-tone-rules.md) resume lo que hace Chatwoot y sus problemas.

## 2. Objetivos / No objetivos
**Objetivos**
1. Evento de regla «La IA lee otro tono del cliente» (`tone_changed`): cuando una lectura cambia el tono o su
   urgencia, en una conversación abierta.
2. Condición «Tono del cliente» (`tone`) en cualquier evento: es o no es positivo, neutral, molesto o urgente,
   o está vacío antes de la primera lectura.

**No objetivos**
- Informe de tono en Informes: queda para la siguiente parte.
- Preguntas libres a la IA dentro de una regla, como la condición Captain de Chatwoot.

## 3. Actores, tenant y permisos
El administrador crea las reglas, como siempre (`automations.manage`). El tenant sale de los metadatos del job.

## 4. Flujos
1. El administrador crea «Cliente molesto»: evento «La IA lee otro tono del cliente», condición «Tono del
   cliente es Molesto o Urgente», acciones «Agregar etiqueta molesto» y «Asignar al equipo Retención».
2. El cliente escribe enojado; la IA lee el tono (0058) y la regla actúa una vez.
3. El cliente sigue molesto: la misma lectura no es un cambio y la regla no vuelve a actuar.
4. Pasa a urgente: es un cambio, la regla actúa otra vez.

## 5. Reglas
- El evento sale solo cuando cambia el tono o la urgencia guardados; un motivo nuevo con el mismo tono no
  cuenta. Una conversación resuelta no dispara el evento.
- «Urgente» en la condición cumple con cualquier lectura con urgencia, sea cual sea el tono.
- Sin lectura todavía, ningún valor cumple (tampoco «no es»): solo «está vacío».
- La condición lee el tono guardado en el momento de evaluar; con «Llega un mensaje del cliente» puede ser la
  lectura de antes de ese mensaje, porque la IA espera unos segundos (0058).
- Las reglas nuevas se guardan apagadas, como siempre.

## 6. Concurrencia e idempotencia
El evento se encola en la misma transacción que guarda la lectura; una lectura más vieja no cambia nada
(0058 §6), así que no hay dos eventos por el mismo cambio. Cada regla se reclama por evento (0031).

## 7. Contratos
- `AutomationEvent` suma `tone_changed`; `AutomationCondition.field` suma `tone` con `in`, `not_in`
  (`positive`, `neutral`, `negative`, `urgent`) y `absent`.
- Migración: la restricción de eventos de `automation_rules` suma `tone_changed`.

## 8. Datos
Sin tablas nuevas.

## 9. UX
Editor de reglas: el evento y el campo nuevos en sus listas, con los valores Positivo, Neutral, Molesto y
Urgente.

## 10. Observabilidad y auditoría
Las corridas de la regla quedan en su historial como cualquier otra.

## 11. Tests
- Dominio: la condición con cada valor, la urgencia, sin lectura y «está vacío»; un valor desconocido se
  rechaza; cualquier evento puede usarla.
- Integración: una regla de `tone_changed` etiqueta al cliente molesto una vez; la misma lectura otra vez no
  la dispara; la urgencia sí; un valor inválido responde 422.
- Panel: el campo y sus valores en el editor.

## 12. Criterios de aceptación
- [ ] Dado un cliente que escribe enojado, una regla por tono lo etiqueta una sola vez.
- [ ] Dado que pasa a urgente, la regla vuelve a actuar.

## 13. Rollout
Directo. Sirve solo con la lectura de tono encendida (0058).

## 14. Clarificaciones
- P: ¿Condición que pregunta a la IA en cada regla, como Chatwoot? → R: no: cuesta un llamado por regla y por
  evento; la lectura ya guardada alcanza y se ve en la conversación.
- P: ¿«Urgente» como tono aparte? → R: es una marca de la lectura; en la condición se trata como un valor más
  para que la regla sea simple de escribir.

## 15. Preguntas abiertas
Ninguna.

## 16. Notas de implementación
- `conversations.SetTone` encola `tone_changed` cuando cambia el tono o la urgencia.
- La base guarda «none» antes de la primera lectura; el adaptador de automations lo pasa como vacío.
- Para probar: [guía de IA](../../docs/guides/ai/README.md), Paso 10.
