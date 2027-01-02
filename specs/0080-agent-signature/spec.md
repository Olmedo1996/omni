# 0080 · Firma por agente

**Estado:** Approved · **Módulo dueño:** replies (la firma); conversations (el editor) · **Depende de:** 0024, 0035, 0039 · **Fecha:** 2027-01-02

## 1. Problema
Los agentes escriben a mano su nombre y su cargo al final de cada email, o no firman. Chatwoot tiene una firma en el
perfil; era uno de los puntos que Diego pidió terminar (2027-01-02). La
[investigación](../../docs/research/chatwoot-signature.md) resume lo que hace Chatwoot y sus problemas.

## 2. Objetivos / No objetivos
**Objetivos**
1. Cada persona guarda una firma por empresa en **Mi perfil**.
2. El editor la agrega debajo de las respuestas (nunca de las notas) cuando está encendida, y la muestra aparte
   mientras se escribe.
3. La persona elige dónde empieza encendida (bandejas de email, todos los canales o ninguno) y puede apagarla o
   encenderla en cada mensaje.

**No objetivos**
- Firmar mensajes de macros, automatizaciones, campañas, la IA o la API.
- Variables dentro de la firma, imágenes o HTML.
- Una firma de la empresa o de la bandeja.

## 3. Actores, tenant y permisos
Cualquier miembro cambia solo su propia firma en la empresa activa (`replies.read`). El tenant y la persona salen de
la sesión.

## 4. Flujos
1. Ana abre **Mi perfil → Firma**, escribe «Ana Gómez / Soporte · Acme», deja «Agregarla de entrada en: Bandejas de
   email» y guarda.
2. En una conversación de email, el editor muestra la firma debajo y el botón **Firmar** encendido. Ana escribe y
   envía: el mensaje sale con una línea en blanco y la firma.
3. En WhatsApp la firma empieza apagada; Ana toca **Firmar** para ese mensaje.
4. Ana borra el texto de la firma y guarda: «Firma quitada.» y el editor ya no muestra el botón.

## 5. Reglas
- Texto plano de hasta 1000 caracteres, con saltos de línea; se quitan los espacios de los extremos. Vacío = sin
  firma. Otros caracteres de control: 422.
- `default_on`: `email` (por defecto), `all` o `none`.
- Va solo en respuestas (`kind: message`), nunca en notas, y no se agrega a un mensaje vacío (por ejemplo, solo con
  archivos).
- Se agrega al enviar: el texto, una línea en blanco y la firma. En canales con formato (0039) cada línea de la
  firma termina en un salto forzado para que conserve sus líneas.
- El límite de caracteres del canal cuenta la firma: el editor deja escribir menos cuando está encendida.
- La elección del interruptor dura mientras la conversación está abierta en el editor.
- Salir de la empresa borra la firma de esa empresa.

## 6. Concurrencia e idempotencia
Una fila por (empresa, persona); guardar la reemplaza (`ON CONFLICT`). El mensaje enviado ya lleva la firma en su
texto, así que un reintento con el mismo `client_message_id` manda lo mismo.

## 7. Contratos
- `GET /api/v1/me/signature` → `{body, default_on}`; sin firma, `body` vacío y `default_on` `email`.
- `PUT /api/v1/me/signature` con `{body, default_on}` → 200 con lo guardado; 422 con el campo.
- Migración: tabla `agent_signatures` con RLS.

## 8. Datos
`agent_signatures (tenant_id, user_id, body, default_on, updated_at)`, clave (tenant_id, user_id), ligada a
`memberships` con borrado en cascada.

## 9. UX
- **Mi perfil → Firma**: campo de texto con contador, «Agregarla de entrada en» y **Guardar firma**.
- Editor: botón **Firmar** (ícono de firma) junto a los demás, marcado cuando está encendida; la firma se ve debajo
  del texto, en gris, con una línea a la izquierda. En una nota no aparece nada.

## 10. Observabilidad y auditoría
Sin logs del texto de la firma. El mensaje enviado queda en el hilo como cualquier otro.

## 11. Tests
- Dominio: limpieza, largo, caracteres inválidos, `default_on`.
- Integración: leer sin firma, guardar, cada persona ve la suya, otra empresa empieza sin firma, 422, vacío la quita,
  salir de la empresa la borra.
- Panel: dónde empieza encendida, el mensaje enviado con y sin firma, nada en notas, guardar y quitar desde el perfil.

## 12. Criterios de aceptación
- [ ] Dada una firma con «Bandejas de email», una respuesta de email sale firmada sin hacer nada.
- [ ] Dado el interruptor apagado, el mensaje sale sin firma.
- [ ] Dada una nota interna, nunca lleva firma.

## 13. Rollout
Directo. Nadie tiene firma hasta que la guarda.

## 14. Clarificaciones
- P: ¿Poner la firma dentro del texto, como Chatwoot? → R: no: obliga a buscarla y sacarla en cada cambio y es la
  fuente de sus errores. Se muestra aparte y se agrega al enviar.
- P: ¿Que el servidor la agregue? → R: no: la API y las automatizaciones no son una persona escribiendo, y el editor
  necesita contarla en el límite del canal mientras se escribe.
- P: ¿Una firma por persona o por empresa? → R: por empresa: quien atiende dos empresas firma distinto en cada una.

## 15. Preguntas abiertas
Ninguna.

## 16. Notas de implementación
- La firma vive en el módulo replies; el editor la recibe de la página como dato (`signature`) y las reglas de cómo se
  agrega están en `conversations/domain/signature.ts`.
- Para probar: [guía de respuestas](../../docs/guides/replies/README.md), Paso 3.
