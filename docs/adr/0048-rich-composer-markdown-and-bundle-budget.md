# ADR-0048 · Editor con formato, Markdown por canal, fuente Geist y nuevo presupuesto de la web

**Estado:** Accepted · **Fecha:** 2026-12-24

## Contexto
La spec 0039 rediseña la bandeja. El cuadro de respuesta gana formato, y cada canal entiende el formato a su manera: WhatsApp usa `*negrita*`, Telegram acepta HTML limitado, el correo HTML y el chat web Markdown. Chatwoot deja la interpretación a cada canal y arrastra errores como los saltos de línea con barras invertidas en WhatsApp (chatwoot#13348).

El paquete inicial de la web mide 250,0 KB con un límite de 250 KB (ADR-0023), así que no cabe nada nuevo en él.

## Decisión
1. **Editor:** el mismo `textarea` con una barra de formato y atajos (Ctrl/Cmd+B, I, K y Shift+X) que escriben el Markdown limitado. Los cambios entran con la inserción de texto del propio navegador, así Ctrl+Z deshace un formato, una mención o una respuesta predefinida sin perder lo escrito antes. El hilo muestra el mensaje enviado con su formato. Revisado al implementar (2026-12-24): la primera versión de esta ADR elegía Lexical 0.54; se descartó porque obligaba a reescribir las menciones, el menú `/`, la inserción en el cursor y sus pruebas, y porque un editor WYSIWYG sin probar con esos flujos repetía el riesgo de chatwoot#10667. Un editor visual sigue siendo posible más adelante sin cambiar el formato guardado.
2. **Formato guardado:** el cuerpo del mensaje es Markdown limitado (negrita, cursiva, tachado, código en línea, bloque de código, listas y enlaces). El servidor lo convierte al enviar, con goldmark (MIT) para leerlo y un renderizador propio por canal: WhatsApp, Telegram (HTML permitido por la Bot API), correo (HTML pasado por el sanitizador de la ADR-0046) y chat web (Markdown).
3. **Fuente:** Geist (OFL-1.1) servida por nosotros como archivo `woff2`, con `font-display: swap`. No cuenta en el presupuesto de JavaScript.
4. **Presupuesto:** el paquete inicial (JS más CSS comprimidos) pasa de 250 KB a 300 KB. Lo que solo usa una pantalla sigue cargándose a demanda.

## Alternativas consideradas
| Opción | Pros | Contras |
|---|---|---|
| TipTap / ProseMirror (libredesk, Chatwoot) | Muy probado, muchas extensiones | Unos 90 KB comprimido; Chatwoot pierde el historial de deshacer en algunos casos (chatwoot#10667) |
| Lexical 0.54 (primera elección) | Edición visual; unos 45 KB a demanda | Reescribir menciones, menú `/`, inserción y deshacer sobre un editor nuevo; pruebas con `contenteditable` poco fiables en jsdom |
| `textarea` con barra que inserta Markdown (elegida) | 0 KB, conserva menciones, `/` y deshacer del navegador | El agente ve las marcas mientras escribe; el hilo muestra el resultado |
| Guardar HTML (libredesk) | Fiel al editor | Hay que sanear HTML de entrada en cada canal; WhatsApp y Telegram no lo usan |
| Convertir en el cliente | Sin trabajo en el servidor | Cada cliente (API, IA, automatizaciones) tendría que repetirlo |
| Mantener 250 KB | Carga inicial mínima | El rediseño no entra sin mover pantallas enteras a carga diferida |

## Consecuencias
- Positivas: formato correcto en cada canal desde un único lugar, con tests por canal; el editor no suma peso a la web.
- Negativas: una dependencia de Go nueva (goldmark); mientras escribe, el agente ve las marcas de Markdown y no el resultado.
- Riesgos: que un canal reciba un formato que no admite. Mitigación: el renderizador de cada canal solo emite lo que el canal acepta y cae a texto plano si falla, con una métrica.

## Cómo se verifica
- `scripts/check-bundle.mjs` usa 300 KB por defecto y CI falla por encima.
- Tests de Go del convertidor con los casos de la spec 0039 §11.
- Tests de la web de la barra, los atajos, el envío con `format: markdown` y el dibujo del Markdown en el hilo.

## Referencias
- Spec 0039 · ADR-0023 · ADR-0046 · `docs/research/inbox-ui-chatwoot-libredesk.md`
