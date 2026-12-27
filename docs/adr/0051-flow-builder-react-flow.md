# ADR-0051 · Lienzo del constructor de flujos: React Flow (`@xyflow/react`)

**Estado:** Accepted · **Fecha:** 2026-12-27

## Contexto
La spec 0063 agrega flujos de conversación que se arman en un lienzo: bloques que se arrastran, flechas desde cada salida de un bloque, zoom, encuadre, minimapa, selección y borrado con el teclado. Chatwoot no tiene constructor visual (los bots se conectan por webhook) y libredesk tampoco. Escribir un lienzo propio con arrastre, conexiones, zoom y accesibilidad de teclado es mucho trabajo y fácil de romper.

El paquete inicial de la web mide 264,3 KB con un límite de 300 KB (ADR-0048), así que el lienzo no puede entrar en él.

## Decisión
1. Usar `@xyflow/react` 13.1.0 (MIT) para el lienzo del constructor, con la versión fijada.
2. Cargarlo solo en la página del constructor (`lazyRouteComponent`), junto con su CSS base. Ninguna otra pantalla lo importa.
3. Los bloques son componentes propios (`nodeTypes`) dibujados con nuestros tokens de diseño; las salidas son `Handle` con el id estable de la salida (`next`, `yes`, `no`, el id de cada opción, `other`, `timeout`, `invalid`), el mismo que guarda el servidor en `source_handle`.
4. El grafo que se guarda es nuestro formato (`FlowGraph` del contrato); la pantalla lo traduce a nodos y flechas de React Flow y vuelve, así cambiar de librería no cambia los datos.

## Alternativas consideradas
| Opción | Pros | Contras |
|---|---|---|
| `@xyflow/react` (elegida) | Muy usado, MIT, arrastre, conexiones, zoom, minimapa y teclado listos; bloques propios | La página del constructor pesa unos 97 KB comprimida (librería, bloques y paneles), a demanda |
| Lienzo propio con SVG | Sin dependencias | Semanas de trabajo en arrastre, zoom, conexiones y accesibilidad; muchos errores posibles |
| Rete.js | Pensado para editores de nodos | Menos usado con React, más piezas que configurar |
| Lista de pasos sin lienzo | Muy simple | No muestra las ramas; Diego pidió arrastrar, conectar y un panel al seleccionar |

## Consecuencias
- Positivas: el constructor tiene arrastre, conexiones, zoom, minimapa y teclado sin escribirlos; los bloques usan los mismos componentes de la web.
- Negativas: una dependencia más en la web y sus dependencias (`@xyflow/system`, `zustand`, `classcat`).
- Riesgos: que una versión nueva cambie la API (la 13 ya cambió los cambios de nodos a `NodeChangeset`). Mitigación: versión fijada y el uso de la librería encerrado en la carpeta del lienzo.

## Cómo se verifica
- `scripts/check-bundle.mjs`: el paquete inicial sigue por debajo de 300 KB (265,2 KB al agregarlo).
- Tests de la web de la traducción entre el grafo y el lienzo, y de los paneles de cada bloque.
- E2E del constructor: crear un flujo, agregar bloques, conectarlos, probarlo y publicarlo.

## Referencias
- Spec 0063 · ADR-0048 · https://reactflow.dev
