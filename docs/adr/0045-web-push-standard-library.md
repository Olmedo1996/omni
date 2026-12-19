# ADR-0045 · Push del navegador con la librería estándar de Go

**Estado:** Accepted (Diego aprobó las recomendaciones de la spec 0030, 2026-12-19) · **Fecha:** 2026-12-19

## Contexto
La spec 0030 manda avisos al navegador aunque el panel esté cerrado (Web Push). Hace falta cifrar cada aviso para el navegador (RFC 8291, `aes128gcm` de RFC 8188) y firmar la petición con un token VAPID (RFC 8292). Chatwoot usa la gema `web-push`. En Go la opción habitual es `SherClockHolmes/webpush-go`, que trae `golang-jwt` y su propio cifrado. CLAUDE.md pide una ADR para dependencias nuevas, y la spec dejó elegir entre una librería pequeña o el cifrado propio.

## Decisión
- El paquete `internal/modules/notifications/adapters/push` implementa el cifrado y la firma con la librería estándar: `crypto/ecdh` (P-256), `crypto/hkdf`, `crypto/aes` con GCM y `crypto/ecdsa` (ES256). Unas 250 líneas, sin dependencias nuevas.
- Un solo registro por aviso (cabe de sobra: el aviso no lleva texto de mensajes), TTL de 24 horas, token de 12 horas con `aud` del servicio de push y `sub` igual a `APP_PUBLIC_URL`.
- Las claves VAPID (`VAPID_PUBLIC_KEY`, `VAPID_PRIVATE_KEY`, base64url) las genera `omni config secrets`; sin ellas no hay push y el resto funciona.
- Solo se aceptan endpoints HTTPS de los servicios de push conocidos (Google, Mozilla, Microsoft, Apple), y se vuelve a comprobar antes de cada envío. `PUSH_ALLOW_ANY_ENDPOINT=true` lo desactiva para pruebas locales y E2E; la configuración lo rechaza en producción.
- 404 o 410 del servicio borra la suscripción; otro error lo reintenta River.

## Alternativas consideradas
| Opción | Pros | Contras |
|---|---|---|
| Librería estándar | Cero dependencias; código corto y revisable; el ejemplo de RFC 8291 lo verifica byte a byte | Cifrado propio que mantener |
| `webpush-go` | Probada en producción por otros | Trae `golang-jwt` y versiones propias de HKDF; API con opciones que no usamos; otra dependencia que vigilar |
| Servicio externo (OneSignal, FCM directo) | Nada que cifrar | Datos de los avisos en un tercero; cuenta y claves por instalación; no sirve en instalaciones propias aisladas |

## Consecuencias
Positivas: el push no añade dependencias ni servicios. Las mismas claves sirven para Chrome, Firefox, Edge y Safari.
Negativas: si el estándar cambia, lo actualizamos nosotros.
Riesgos: un error de cifrado haría que los navegadores descartaran los avisos sin decir nada; la prueba con el ejemplo del RFC y la prueba de ida y vuelta lo detectan.

## Cómo se verifica
`push_test.go` cifra el ejemplo del Apéndice A de RFC 8291 y compara el resultado byte a byte, descifra lo que envía `Sender` en un servicio push falso, comprueba la firma ES256 del token VAPID y que 404/410 se tratan como suscripción caducada. Las pruebas de integración usan el mismo servicio falso.

## Referencias
- RFC 8291 (Message Encryption for Web Push), RFC 8188 (aes128gcm), RFC 8292 (VAPID).
- `specs/0030-notifications/spec.md` §5.9, P5.
