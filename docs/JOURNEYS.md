# User journeys de omni

> **Para qué sirve:** describir de punta a punta lo que hace cada tipo de persona con omni, para que el alcance del MVP (`specs/0000-mvp-scope`) y cada spec partan de recorridos reales y no de pantallas sueltas. Los términos están en [GLOSSARY.md](GLOSSARY.md).
> **Fuentes:** `docs/PROJECT_CONTEXT.md`, `docs/MESSAGING_AND_CHANNELS.md`, [02 Problemas de Chatwoot y soluciones](plan/02_PROBLEMAS_CHATWOOT_Y_SOLUCIONES.md), [UX_PRINCIPLES](design/UX_PRINCIPLES.md), [chatwoot-features.md](research/chatwoot-features.md), [chatwoot-data-model.md](research/chatwoot-data-model.md), `research/chatwoot-issues.md` (PR #6) y las ADR Accepted ([índice](adr/README.md)). Fecha: 2026-12-05.
> **Orden de canales** (ADR-0028): WhatsApp → Telegram → widget → email, siempre después del canal `simulator` (ADR-0025). Los journeys usan ese orden en sus variantes.

## 0. Cómo leer este documento

Cada journey tiene: **objetivo**, **disparador**, **pasos** (lo que ve y hace la persona), **lo que omni garantiza** (invariantes que una spec debe convertir en tests), **variantes por canal**, **casos límite** y **fase** del roadmap ([06](plan/06_ROADMAP_FASES.md)). Las marcas **(omni)** señalan comportamiento que Chatwoot no tiene de serie.

| Actor | Quién es | Rol | Journeys |
|---|---|---|---|
| Cliente final | Persona que escribe a la empresa por WhatsApp, Telegram, el widget o email | — (contacto) | C1–C4 |
| Agente | Atiende conversaciones a diario | `agent` | A1–A8 |
| Supervisor | Dirige el turno: cola, reparto, SLA, calidad | `supervisor` (omni) | S1–S5 |
| Admin | Configura el tenant | `admin` | D1–D7 |

Fuera de alcance aquí: administrador de plataforma, usuario de solo lectura y desarrollador que integra por API (API pública en F5).

---

## 1. Cliente final

El cliente final no ve omni: ve su app de mensajería, el widget o su correo. Lo que le importa es que le respondan una sola vez, en orden y sin repetirle lo que ya dijo.

### C1 · Escribir por primera vez
- **Objetivo:** pedir ayuda.
- **Disparador:** el cliente envía un mensaje al número, bot, widget o buzón de la empresa.
- **Pasos:**
  1. Escribe (puede enviar varios mensajes seguidos, fotos o un álbum).
  2. Recibe, si el inbox lo tiene configurado, un mensaje automático (bienvenida o fuera de horario).
  3. Recibe la respuesta de un agente en el mismo hilo de su app.
- **Lo que omni garantiza:**
  - El proveedor puede reintentar el webhook o mandarlo dos veces: se guarda **un** mensaje por id del proveedor ([02 §1](plan/02_PROBLEMAS_CHATWOOT_Y_SOLUCIONES.md#1-mensajes-duplicados-y-múltiples-entradas)).
  - Dos primeros mensajes simultáneos (álbum, texto + audio) crean **una** conversación (ADR-0029).
  - El orden mostrado al agente es el de llegada a omni por `seq`, no el reloj del proveedor (ADR-0021).
  - El mensaje automático se envía una sola vez aunque el job se reintente (`automation_executions`).
- **Variantes por canal:**
  - **WhatsApp:** el primer mensaje abre la ventana de 24 h; el contacto se identifica por su `wa_id`.
  - **Telegram:** el cliente debe abrir el bot y pulsar *Iniciar* antes de que la empresa pueda escribirle; se identifica por su `chat_id`.
  - **Widget:** el visitante es anónimo (token del navegador) hasta que deja su email o el sitio lo identifica; puede ver el estado "en línea / responderemos en X".
  - **Email:** cada hilo nuevo puede ser una conversación nueva si el inbox lo configura así (ADR-0029); la respuesta llega como correo en el mismo hilo.
- **Casos límite:** mensaje de un tipo no soportado (se guarda un marcador visible, no se descarta); adjunto grande o que falla al descargar (se reintenta, el mensaje existe igual); webhook falso o sin firma (se rechaza, nunca crea contacto).
- **Fase:** F2 con el simulador; F3 por canal.

### C2 · Seguir la conversación
- **Objetivo:** añadir información o responder a una pregunta del agente.
- **Pasos:** el cliente escribe de nuevo; el mensaje se agrega a su conversación activa y el agente lo ve al instante.
- **Lo que omni garantiza:** mientras haya una conversación activa (`open`, `pending`, `snoozed`) no se crea otra; una conversación pospuesta vuelve a `open` cuando el cliente escribe.
- **Variante WhatsApp:** si la ventana de 24 h se cerró, el agente solo puede responder con plantilla (ver A4).

### C3 · Volver días después
- **Objetivo:** retomar el tema o abrir uno nuevo.
- **Pasos:** el cliente escribe tras una conversación resuelta.
- **Lo que omni garantiza:** si se resolvió hace menos de N días (7 por defecto, configurable por inbox), se **reabre** y el agente ve el historial; si no, se crea una conversación nueva enlazada al mismo contacto (ADR-0029).
- **Caso límite:** el dueño anterior está desconectado al reabrir. La política (conservar dueño, devolver a la cola o según presencia) queda abierta para la spec de asignación (`chatwoot-issues.md` §6, pregunta 4).

### C4 · Recibir un mensaje iniciado por la empresa
- **Objetivo:** recibir un aviso o seguimiento que no pidió en ese momento.
- **Pasos:** un agente o una regla envía un mensaje fuera de una conversación activa.
- **Variantes:** **WhatsApp** exige plantilla aprobada fuera de la ventana (coste por mensaje, ADR-0028); **Telegram** solo si el cliente inició el bot alguna vez; **widget** solo si el visitante vuelve al sitio o dejó email; **email** sin restricción técnica, con SPF/DKIM/DMARC configurados.
- **Fase:** F3 (envío puntual de plantilla por un agente). Campañas masivas: después (F5).

---

## 2. Agente

### A1 · Empezar el turno
- **Pasos:**
  1. Inicia sesión (email + contraseña, o SSO del tenant en F4) y, si pertenece a varios tenants, elige uno.
  2. Se pone **en línea**; la bandeja muestra sus vistas ("Mis abiertas", "Sin asignar", vistas guardadas) en el layout de 3 columnas.
  3. Ve contadores por vista y conversaciones con SLA en riesgo arriba.
- **Lo que omni garantiza:** pasar a `online` dispara el drenado de la cola si hay asignación automática **(omni)** ([02 §4](plan/02_PROBLEMAS_CHATWOOT_Y_SOLUCIONES.md#4-enrutamiento-y-asignación-automática)); solo ve inboxes a los que pertenece y datos de su tenant (RLS).
- **Fase:** F1 (login, tenant) · F2 (bandeja) · F4 (vistas guardadas, SLA, SSO).

### A2 · Tomar una conversación sin asignar
- **Pasos:** abre "Sin asignar", lee la conversación y pulsa **Tomar** (o atajo de teclado).
- **Lo que omni garantiza:** "Tomar" es atómico: si otro agente la tomó un instante antes, recibe `409` y la UI muestra quién **(omni)** (ADR-0030). Queda en el timeline.
- **Fase:** F2.

### A3 · Recibir una conversación asignada automáticamente
- **Pasos:** la conversación aparece en "Mis abiertas" con notificación; el timeline dice por qué se le asignó ("asignada por carga mínima entre 4 agentes").
- **Lo que omni garantiza:** nunca se supera su capacidad aunque varios workers asignen a la vez; no recibe asignaciones si está `offline` o `away` **(omni)**.
- **Fase:** F4.

### A4 · Responder
- **Pasos:**
  1. Escribe en el editor; inserta una respuesta predefinida con `/` o adjunta un archivo.
  2. Ve el aviso de colisión si otro agente está mirando o escribiendo ("Ana está respondiendo").
  3. Envía; el mensaje aparece al instante (optimista) con su estado de entrega: enviando → enviado → entregado → leído, o fallido con botón **Reintentar**.
- **Lo que omni garantiza:**
  - Doble clic o reintento de red no duplica el envío (`client_message_id`) **(omni)**.
  - Si otro agente respondió después de lo último que vio, `409 stale_conversation` y la UI pregunta "¿Enviar igualmente?" **(omni)** ([02 §3](plan/02_PROBLEMAS_CHATWOOT_Y_SOLUCIONES.md#3-lock-de-conversación-y-colisión-de-agentes)).
  - Con `reply_policy = assignee_only`, un agente que no es dueño no puede enviar al cliente; sí puede dejar notas internas.
  - Si el proveedor no confirma, el estado queda `unknown` y no se reenvía a ciegas.
  - El envío al proveedor ocurre fuera de la transacción, en un job (`outbound:<provider>`).
- **Variantes por canal:** **WhatsApp** fuera de la ventana de 24 h el editor solo ofrece plantillas; **Telegram** admite edición y respuestas citadas según la matriz de capacidades; **widget** muestra "escribiendo" al visitante; **email** muestra asunto, CC y firma, y respeta el hilo.
- **Fase:** F2 (simulador) · F3 (canales reales).

### A5 · Colaborar sin quitarle la conversación al dueño
- **Pasos:** escribe una **nota interna** con `@mención`; el mencionado recibe notificación y puede unirse como participante.
- **Lo que omni garantiza:** una nota interna nunca sale al cliente (dirección `internal` comprobada en el servidor).
- **Fase:** F2 (notas) · F4 (notificaciones).

### A6 · Traspasar o pedir una conversación
- **Pasos:** el dueño la **traspasa** a otro agente o equipo con una nota. Otro agente puede **solicitar el traspaso**; el dueño acepta o decide un supervisor.
- **Lo que omni garantiza:** cada cambio de dueño usa `version` y queda en el timeline (ADR-0030, ADR-0022). Solicitud de traspaso **(omni)**.
- **Fase:** F2 (traspaso) · F4 (solicitud).

### A7 · Organizar y cerrar
- **Pasos:** aplica etiquetas, prioridad o una **macro**; pospone hasta una fecha (`snoozed`) o **resuelve**. Al resolver o posponer, omni abre la siguiente conversación de su vista.
- **Lo que omni garantiza:** las transiciones de estado son válidas por máquina de estados; dos cambios simultáneos (p. ej. dos supervisores con la prioridad) no se pisan en silencio (`409`); si llega un mensaje del cliente mientras resuelve, la conversación queda abierta con el mensaje nuevo ([02 §2](plan/02_PROBLEMAS_CHATWOOT_Y_SOLUCIONES.md#2-race-conditions-al-crearactualizar-conversaciones)).
- **Fase:** F2 (estados) · F4 (macros, etiquetas, siguiente automática).

### A8 · Buscar y consultar al contacto
- **Pasos:** busca por nombre, teléfono, email o texto de mensajes; abre la ficha del contacto (identidades por canal, atributos, conversaciones anteriores).
- **Lo que omni garantiza:** la búsqueda está acotada a su tenant e inboxes, con presupuesto de consultas y error visible si expira (`chatwoot-issues.md` §5).
- **Fase:** F2 (ficha) · F4 (búsqueda full-text).

---

## 3. Supervisor **(omni)**

En Chatwoot estas tareas las hace un administrador o un rol personalizado enterprise. En omni el supervisor es un rol base (`chatwoot-features.md` T4).

### S1 · Vigilar la cola y la carga
- **Pasos:** abre el panel del turno: conversaciones sin asignar y su antigüedad, carga por agente (`open_count` / `max_open`), quién está en línea, SLA en riesgo.
- **Lo que omni garantiza:** los datos de carga salen de PostgreSQL y se reconcilian con un job; no se desincronizan como el round robin en Redis ([02 §4](plan/02_PROBLEMAS_CHATWOOT_Y_SOLUCIONES.md#4-enrutamiento-y-asignación-automática)).
- **Fase:** F4.

### S2 · Reasignar
- **Pasos:** reasigna una conversación (o varias, en bloque) a otro agente o equipo, o la devuelve a la cola.
- **Lo que omni garantiza:** el supervisor puede reasignar siempre, aunque la conversación tenga dueño (ADR-0030); la acción respeta `version` y queda auditada.
- **Fase:** F2 (individual) · F4 (en bloque).

### S3 · Resolver solicitudes de traspaso
- **Pasos:** recibe la solicitud cuando el dueño no responde o no acepta, y decide.
- **Fase:** F4.

### S4 · Entender por qué pasó algo
- **Pasos:** en una conversación, lee en el timeline qué regla se ejecutó (y su versión), por qué se asignó a quien se asignó, o por qué **no** se asignó (sin agentes elegibles).
- **Lo que omni garantiza:** cada ejecución de regla y cada decisión de asignación deja registro, también los "no hice nada" **(omni)** (`automation_executions`, `assignment_decisions`).
- **Fase:** F4.

### S5 · Revisar el rendimiento del equipo
- **Pasos:** consulta reportes básicos (volumen, primera respuesta, resolución, cumplimiento de SLA) por inbox, equipo o agente, con la zona horaria del tenant.
- **Lo que omni garantiza:** los reportes leen de modelos de lectura, no bloquean la operación.
- **Fase:** F4.

---

## 4. Admin

### D1 · Crear el tenant e invitar al equipo
- **Pasos:** se registra, crea la organización (nombre, zona horaria, idioma), invita miembros por email con rol `admin`, `supervisor` o `agent`, y crea equipos.
- **Lo que omni garantiza:** el tenant se toma de la sesión, nunca del formulario; la invitación caduca y es de un solo uso (**suposición**: plazo y reenvío los fija la spec de tenancy).
- **Fase:** F1.

### D2 · Conectar WhatsApp (canal 1)
- **Pasos:** asistente paso a paso: credenciales de la app de Meta, número, verificación del webhook, prueba de envío con `hello_world`; luego elige inbox y miembros.
- **Lo que omni garantiza:** credenciales cifradas; URL de webhook con token opaco por conexión (no el número ni el token del proveedor); panel de salud de la conexión ("sin eventos desde hace 2 h", "el token caduca en 5 días") **(omni)**. Un mismo número no puede estar activo en dos tenants (pregunta abierta en `chatwoot-data-model.md` §5).
- **Fase:** F3.

### D3 · Conectar Telegram (canal 2)
- **Pasos:** pega el token del bot de @BotFather; omni registra el webhook con `secret_token` y muestra el enlace del bot.
- **Lo que omni garantiza:** el token del bot nunca aparece en la URL del webhook ni en logs (en Chatwoot sí va en la ruta, `chatwoot-features.md` F9).
- **Fase:** F3.

### D4 · Instalar el widget (canal 3)
- **Pasos:** configura colores, mensaje de bienvenida, horario y dominios permitidos; copia el snippet en su sitio; prueba desde el propio sitio.
- **Lo que omni garantiza:** el widget solo carga en los dominios permitidos y la identidad del visitante se verifica con HMAC si el sitio la envía (`chatwoot-features.md` W3, W4).
- **Fase:** F3.

### D5 · Conectar email (canal 4)
- **Pasos:** configura IMAP/SMTP del buzón de soporte, firma y si cada hilo es una conversación nueva.
- **Lo que omni garantiza:** hilos unidos por cabeceras estándar; HTML del correo mostrado en iframe aislado. Microsoft 365 / Google con OAuth: pregunta abierta (`chatwoot-features.md` §6.1).
- **Fase:** F3.

### D6 · Configurar reglas de operación
- **Pasos:** por inbox: horario laboral, mensaje fuera de horario, `reply_policy` (`open` o `assignee_only`), ventana de reapertura, estrategia de asignación y capacidad por agente; reglas de automatización con constructor visual, **modo prueba** y orden explícito; SLA básicos.
- **Lo que omni garantiza:** una regla no se puede guardar si referencia algo inválido (agente no elegible, inbox de otro tenant); las reglas se ejecutan en el orden definido y con límite de profundidad ([02 §5](plan/02_PROBLEMAS_CHATWOOT_Y_SOLUCIONES.md#5-reglas-automáticas-automation)).
- **Fase:** F2 (`reply_policy`, reapertura) · F4 (asignación, reglas, SLA).

### D7 · Seguridad de acceso
- **Pasos:** activa MFA obligatorio, configura SSO OIDC (Keycloak, Entra ID, Google…), mapea grupos a roles y, si quiere, desactiva el login local.
- **Fase:** F4 (OIDC, MFA) · F5 (SAML, LDAP, SCIM) (ADR-0031).

---

## 5. Recorrido de extremo a extremo (resumen)

```text
Cliente (WhatsApp) ──webhook──▶ ingest: verifica firma · recibo único · contacto+identidad · conversación activa única · mensaje con seq
                                   │ (misma transacción: outbox + jobs River)
                                   ├─▶ automation: reglas en orden, una ejecución por evento
                                   ├─▶ assignment: agente online con capacidad (SKIP LOCKED) o cola de espera
                                   └─▶ realtime: la bandeja del agente se actualiza
Agente ──Tomar/Responder──▶ api: version / last_seen_seq / client_message_id ──▶ job outbound:whatsapp ──▶ estados de entrega monótonos
Supervisor ──▶ timeline explica reglas y asignaciones · panel de cola y carga · reasignación auditada
```

## 6. Preguntas abiertas que afectan a los journeys

1. Política al reabrir con el dueño desconectado (C3) · `chatwoot-issues.md` §6.4.
2. Unicidad del número de WhatsApp entre tenants (D2) · `chatwoot-data-model.md` §5.1.
3. Usuarios globales con varios tenants o usuario por tenant (A1, D1) · `chatwoot-data-model.md` §5.2.
4. Email con OAuth en el MVP (D5) · `chatwoot-features.md` §6.1.
5. Fusión de contactos en el MVP cuando la misma persona escribe por WhatsApp y email (A8) · `chatwoot-features.md` §6.8.
6. Si el supervisor puede editar reglas y SLA o solo verlos (S4, D6) · **suposición actual:** solo verlos; lo confirma la spec de roles.
