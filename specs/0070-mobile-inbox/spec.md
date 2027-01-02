# 0070 · La bandeja en el celular

**Estado:** Approved · **Módulo dueño:** conversations (web) · **Fecha:** 2027-01-02

## 1. Problema
En un celular la bandeja ya muestra una columna por vez (lista o conversación, spec 0015), pero el panel del contacto (datos, atributos, pedidos, oportunidades, copiloto, recordatorios) no se ve por debajo de 1024 px: en un celular o una tableta el agente no puede ver ni cambiar nada del contacto. Además el alto de la bandeja no sigue al teclado, así que en Android el cuadro de respuesta puede quedar tapado, y en el iPhone la barra de inicio tapa el borde de abajo.

Es uno de los puntos que Diego dejó para después de las llamadas (2026-12-30) y pidió seguir con el roadmap (2027-01-02). La [investigación](../../docs/research/chatwoot-mobile-inbox.md) resume cómo lo hace Chatwoot v4.21.0.

## 2. Objetivos / No objetivos
**Objetivos**
1. Debajo de 1024 px, un botón **Contacto** en el encabezado de la conversación abre el mismo panel del contacto en una hoja lateral, que se cierra con la X, **Esc** o tocando fuera.
2. El alto de la bandeja sigue a la parte visible de la pantalla, así el cuadro de respuesta queda arriba del teclado.
3. Márgenes seguros del iPhone en el cuadro de respuesta y en la ventana de llamada; la ventana de llamada ocupa el ancho del celular.

**No objetivos**
- Apps nativas: omni ya es instalable (spec 0030).
- Gestos (deslizar para resolver): se puede sumar después.
- Rediseñar Ajustes para el celular: sus páginas ya tienen una columna.

## 3. Actores, tenant y permisos
Cualquier persona del panel; el panel del contacto muestra lo mismo que en la computadora, con los mismos permisos.

## 4. Flujos
1. El agente abre una conversación en el celular. Arriba, junto a **Volver**, está **Contacto**.
2. Toca **Contacto**: la hoja lateral muestra el panel. Cambia una etiqueta o un atributo y la cierra; el hilo sigue donde estaba.
3. Toca el cuadro de respuesta: el teclado sube y el cuadro queda visible arriba de él.

## 5. Reglas
- La hoja solo existe debajo de `lg` (1024 px); desde `lg` el panel sigue como columna.
- Resolver desde la hoja la cierra, igual que resolver desde el panel abre la siguiente conversación.
- Cambiar de conversación cierra la hoja.

## 6. Concurrencia e idempotencia
Solo interfaz: nada nuevo en el servidor.

## 7. Contratos
Sin cambios en la API.

## 8. Datos
Sin cambios.

## 9. UX
- Botón **Contacto** con ícono de persona, `lg:hidden`, con nombre accesible.
- Hoja lateral a la derecha, todo el ancho en el celular y hasta 24 rem desde `sm`, con su propio desplazamiento.
- `index.html`: `viewport-fit=cover, interactive-widget=resizes-content`. La bandeja usa `100dvh` menos el encabezado.

## 10. Observabilidad y auditoría
Nada nuevo.

## 11. Tests
- Prueba del panel con pantalla angosta: **Contacto** abre la hoja con el panel y **Esc** la cierra; cambiar de conversación la cierra.

## 12. Criterios de aceptación
- [ ] Dado un celular, cuando el agente toca **Contacto**, entonces ve el panel del contacto y puede cerrarlo.
- [ ] Dado un celular con el teclado abierto, el cuadro de respuesta se ve.

## 13. Rollout
Directo, sin ajuste.

## 14. Clarificaciones
- P: ¿Hoja o página aparte para el contacto? → R: hoja: no pierde el hilo ni el borrador, y es lo que hace shadcn con el menú lateral en el celular.
- P: ¿Guardar si la hoja queda abierta, como Chatwoot? → R: no: abrirla es algo del momento, y así no cambia lo que se ve en la computadora.

## 15. Preguntas abiertas
Ninguna.

## 16. Notas de implementación

- El panel del contacto como columna solo se monta desde `lg`; debajo, la hoja monta el mismo `ConversationContact`, así nunca hay dos a la vez.
- `useBelowLg` vive en `@omni/ui/hooks/use-narrow` junto a `useIsMobile` (que es debajo de `md`).
- La ventana de llamada ocupa el ancho del celular con 0,5 rem de margen y vuelve a 20 rem desde `sm`.
- Para probar: [guía de la bandeja](../../docs/guides/inbox/README.md), Paso 7.
