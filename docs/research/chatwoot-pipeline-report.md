# Chatwoot y el informe de un embudo de ventas

Investigación para la spec [0073](../../specs/0073-pipeline-report/spec.md). Chatwoot v4.21.0, solo
comportamiento visible y código fuera de `enterprise/`.

## Qué tiene Chatwoot

- **No tiene oportunidades ni embudo.** Su CRM se limita a contactos, empresas y notas; no hay
  etapas, valores ni ganadas o perdidas. Nuestro embudo (spec 0060) no tiene equivalente allí, así
  que no hay un informe que copiar.
- **Sus informes** (Informes → Resumen, Agentes, Etiquetas, Bandejas, Equipos) sí marcan un estilo
  que la gente ya conoce:
  - Un período fijo arriba: últimos 7 días, 30 días, 3 meses, 6 meses, el último año, o un rango a
    medida (`settings/reports/constants.js`).
  - Tarjetas con el número grande del período y su cambio contra el período anterior.
  - Una tabla por agente, equipo o bandeja con las mismas métricas.

## Problemas de Chatwoot que evitamos

- **Cuentas que no cuadran.** Sus informes de conversaciones cuentan por fecha de evento, y en los
  foros se repite la queja de que los totales cambian según la pestaña. Aquí cada número dice por
  qué fecha cuenta: el embudo por la fecha en que se creó la oportunidad, ganadas y perdidas por la
  fecha en que se cerraron, y lo abierto es lo de hoy.
- **Informes lentos en cuentas grandes.** Chatwoot calcula sobre eventos guardados aparte. El
  nuestro es una consulta sobre las oportunidades y su historial del embudo elegido, con el
  período acotado a un año y solo 5 motivos y 50 responsables.
- **Personas que ya no están.** Chatwoot muestra «—» en la tabla de agentes cuando alguien se fue.
  Nosotros lo decimos en palabras: «Ya no está en la empresa».

## Qué tomamos

- Los mismos períodos cerrados (7, 30, 90 días y un año), sin rango a medida por ahora.
- Tarjetas arriba, tabla por responsable abajo.
- Nada de cambio contra el período anterior en esta primera versión: con pocos datos por
  período confunde más de lo que ayuda (queda en §15 de la spec).
