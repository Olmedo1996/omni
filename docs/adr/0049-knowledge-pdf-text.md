# ADR-0049 · Texto de los PDF de la base de conocimiento: `ledongthuc/pdf`, sin guardar el archivo

**Estado:** Accepted · **Fecha:** 2026-12-24

## Contexto

La spec 0041 (parte 3) agrega los PDF como fuente de la base de conocimiento: manuales, listas de precios, políticas. La IA y la búsqueda necesitan su texto, no el archivo. Go no lee PDF en su librería estándar, y un PDF que sube una persona es una entrada no confiable: puede estar roto, cifrado, ser una imagen escaneada sin texto o estar armado para colgar o romper un lector.

## Decisión

- **Lector:** `github.com/ledongthuc/pdf` (BSD-3, Go puro, sin cgo), descendiente de `rsc.io/pdf` con extracción de texto por página y pruebas de archivos malformados.
- **Dónde corre:** en el servidor, dentro del pedido de subida y fuera de toda transacción, con límites: 10 MB por archivo, 500 páginas, 100 000 caracteres de texto (el límite de un artículo), 20 segundos, y un `recover` que convierte un pánico del lector en «no se pudo leer».
- **Qué se guarda:** solo el texto extraído (como el cuerpo de un artículo) y el nombre del archivo. El PDF no se guarda: no hay que asegurar, servir ni purgar otro archivo, y reemplazarlo es subir otro.
- **Sin OCR:** un PDF sin texto (escaneado) se rechaza con un motivo claro.

## Alternativas consideradas

| Opción | Pros | Contras |
|---|---|---|
| `pdfcpu` | Muy completo, mantenido | Grande; pensado para editar PDF, la extracción de texto es limitada |
| `rsc.io/pdf` | Pequeño, del mismo autor que Go | Sin mantenimiento; sin texto por página |
| `pdftotext` (poppler) en el contenedor | Muy buena extracción | Binario externo con cgo y C, otra superficie de ataque y otra imagen que mantener |
| Mandar el PDF al proveedor de IA | Lee también escaneados | Costo por archivo, depende del proveedor elegido y saca el documento de la empresa |
| Guardar el PDF en S3 | Se podría descargar el original | Otro archivo que proteger y purgar, para algo que la base no necesita |

## Consecuencias

- Positivas: un módulo pequeño sin cgo; el texto entra al mismo camino que un artículo (fragmentos, embeddings, búsqueda, borrador o publicado).
- Negativas: PDF con columnas o tablas complejas pueden quedar con el texto en un orden imperfecto; los escaneados no sirven sin OCR; no se puede descargar el original desde omni.
- Riesgos y mitigaciones: un PDF hostil se acota por tamaño, páginas, tiempo y `recover`; la versión queda fija en `go.mod` y `govulncheck` corre en el CI.

## Cómo se verifica

Pruebas del adaptador con PDF generados en la prueba (texto en varias páginas, sin texto, cifrado, roto, demasiado largo), la integración de punta a punta de la spec 0041 y el E2E que sube un PDF.

## Referencias

- Spec 0041 §17 y §18.
- https://github.com/ledongthuc/pdf
