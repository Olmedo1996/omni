# Principios de UX

> Propios del producto. Toda pantalla nueva se diseña y revisa contra esta lista. Se completa en la Fase 0 (tareas 0.5, 0.9 y 0.10).

## 1. Productividad del agente
- **Layout de 3 columnas** en la bandeja: navegación y vistas a la izquierda, lista de conversaciones en el centro, conversación + panel de contacto a la derecha (panel plegable).
- **Teclado primero**: todo se puede hacer sin ratón. Paleta de comandos con `Ctrl/Cmd+K` (ir a, asignar, resolver, aplicar macro, etiqueta, cambiar estado). Atajos visibles en tooltips y en una hoja de ayuda (`?`).
- **Siguiente conversación automática** al resolver o posponer.
- **Vistas guardadas** (filtros combinables guardados en la URL y compartibles: "Mis abiertas", "Sin asignar de WhatsApp", "SLA en riesgo").
- **Macros** y respuestas predefinidas con variables, insertables con `/` en el editor.

## 2. Claridad del estado
- Estado de entrega de cada mensaje visible (enviando, enviado, entregado, leído, fallido con botón reintentar, incierto).
- Quién es dueño de la conversación, quién más la está viendo o escribiendo (avatares + aviso sobre el editor).
- Por qué pasó algo: asignaciones y reglas automáticas aparecen como eventos en el timeline ("La regla X asignó al equipo Finanzas").
- Indicadores de SLA con tiempo restante.
- Estado de conexión del cliente (conectado, reconectando, sin conexión) sin bloquear la lectura.

## 3. Rapidez percibida
- Respuesta inmediata con optimistic updates; nunca spinners de pantalla completa en acciones frecuentes.
- Listas y timeline virtualizados; abrir una conversación < 300 ms con caché.
- Skeletons solo en la primera carga.

## 4. Diseño visual
- Sobrio, denso pero legible: el contenido (mensajes) es protagonista.
- Tokens de diseño únicos (`web/packages/ui`): color, espaciado, radios, tipografía; modo claro y oscuro desde el día 1.
- Componentes accesibles (Radix vía shadcn/ui), contraste AA, foco visible.

## 5. Multicanal sin confusión
- Icono y color de canal en cada conversación y mensaje.
- El editor muestra solo las capacidades del canal (p. ej. plantillas fuera de la ventana de 24 h en WhatsApp, asunto y CC en email).

## 6. Administración
- Asistentes paso a paso para conectar canales, con diagnóstico ("el webhook no recibe eventos desde hace 2 h", "el token caduca en 5 días").
- Reglas automáticas con constructor visual, modo prueba y log de ejecuciones.
