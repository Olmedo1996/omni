# Cómo usa Chatwoot la bandeja en el celular (v4.21.0)

Investigación para la spec 0070. Se leyó el código del panel de Chatwoot v4.21.0 (`app/javascript/dashboard`, sin la carpeta `enterprise/`) solo para ver el comportamiento. Consulta del 2027-01-02.

## Qué hace Chatwoot

- **Una columna por vez:** `ConversationView.vue` muestra la lista o la conversación según haya una abierta (`showConversationList`, `showMessageView`), igual que omni desde la spec 0015.
- **Menú lateral:** en pantallas angostas el menú se abre con un botón flotante abajo a la izquierda (`MobileSidebarLauncher.vue`, `md:hidden`), que se corre cuando el menú está abierto.
- **Panel del contacto:** `ConversationSidebar.vue` es `fixed` y ocupa todo el ancho hasta `max-w-sm` en el celular, con sombra, encima del hilo; desde `md` pasa a una columna fija de 320 px. Se abre y se cierra con el mismo ajuste de interfaz que en la computadora (`is_contact_sidebar_open`), así que el estado se comparte entre pantallas.
- **Apps aparte:** para el uso diario en el celular Chatwoot ofrece sus apps nativas de iOS y Android; el panel web en el celular es una versión reducida.

## Qué tomamos y qué evitamos

| Tema | Chatwoot | omni |
|---|---|---|
| Lista y conversación | una por vez | igual (ya estaba) |
| Panel del contacto en el celular | capa fija encima del hilo, con el mismo ajuste que en la computadora | hoja lateral que se abre con **Contacto** en el encabezado, solo en pantallas angostas, y se cierra con **Esc**, la X o tocando fuera; no cambia lo que se ve en la computadora |
| Teclado del celular | el alto fijo de la página no cambia con el teclado | el alto sigue a la pantalla visible (`dvh` y `interactive-widget=resizes-content`), así el cuadro de respuesta queda arriba del teclado |
| Bordes del iPhone | sin margen para la barra de inicio | márgenes seguros (`env(safe-area-inset-*)`) en el cuadro de respuesta y la ventana de llamada |
| App | apps nativas aparte | la misma app instalable (PWA, spec 0030) |

Lo de «qué evitamos» sale de leer el código: el alto fijo y el panel que comparte el ajuste de la computadora son decisiones del código, no reportes de usuarios.
