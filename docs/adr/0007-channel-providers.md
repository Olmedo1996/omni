# ADR-0007 · Canales con puertos y adaptadores

**Estado:** Accepted (Diego, 2026-12-05) · **Fecha:** 2026-11-23

## Contexto
omni empieza con WhatsApp, Telegram y email (ADR-0028), pero debe poder sumar Instagram, Messenger, SMS o una red que aún no existe **sin tocar el núcleo** (conversaciones, mensajes, asignación, automatizaciones). Cada proveedor tiene capacidades distintas (plantillas, ventana de 24 h, hilos, reacciones…) y fallos propios (reintentos, duplicados, desorden). Detalle en `docs/MESSAGING_AND_CHANNELS.md`.

## Decisión
Arquitectura hexagonal (puertos y adaptadores) aplicada a los canales:
- **Puertos** (interfaces Go definidas por el núcleo, pequeñas y por capacidad): verificar webhook, parsear evento entrante a un evento normalizado, enviar mensaje, descargar media, catálogo de plantillas, mapear estados de entrega, autorizar OAuth. Un proveedor implementa **solo** las capacidades que tiene; el núcleo pregunta por la capacidad antes de usarla.
- **Adaptadores**: uno por proveedor en `internal/modules/channels/<proveedor>/`. Traducen entre el formato del proveedor y el modelo normalizado. No deciden asignación, resolución ni reglas de negocio del tenant.
- **Registro**: el composition root (`internal/bootstrap`) registra cada adaptador por tipo de canal. Añadir un canal = un paquete nuevo + una línea de registro + su fila en `docs/channels/CAPABILITIES.md` + fixtures de contrato.
- **Matriz de capacidades** versionada (`docs/channels/CAPABILITIES.md`), con versión de API y fecha de verificación por proveedor.
- El canal `simulator` (ADR-0025) es un adaptador más y sirve de referencia para los demás.

## Alternativas consideradas
| Opción | Pros | Contras |
|---|---|---|
| Interfaz única grande para todos los canales | Simple al principio | Obliga a implementar métodos vacíos; cada canal nuevo toca la interfaz y a todos los demás |
| Lógica por canal dentro del núcleo (`if channel == …`) | Rápido para el primero | Cada canal nuevo modifica el núcleo; es el problema que se quiere evitar |
| **Puertos pequeños por capacidad (elegida)** | Canal nuevo sin tocar el núcleo; capacidades explícitas | Algo más de código de cableado |

## Consecuencias
- Positivas: añadir un canal es aditivo; los fallos de un proveedor quedan aislados en su adaptador; se puede probar el núcleo entero con el simulador.
- Negativas: hay que mantener la matriz de capacidades y los fixtures de cada proveedor.
- Riesgo: que se cuele lógica de proveedor en el núcleo. Mitigación: revisión con el subagente `architect` y reglas de dependencias.

## Cómo se verifica
- `depguard`/`go-arch-lint` en CI: los módulos del núcleo no importan `channels/<proveedor>`.
- Tests de contrato por adaptador con fixtures saneados; el núcleo se prueba con `simulator`.
- La skill `/new-channel` sigue estos pasos para cada canal nuevo.
