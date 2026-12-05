# ADR-0028 · Canales iniciales

**Estado:** Accepted (orden revisado por Diego el 2026-12-05) · **Fecha:** 2026-11-23 · **Revisión:** 2026-12-05

## Contexto
El orden original (23/11/2026) era widget web → WhatsApp → email → Telegram. El 05/12/2026 Diego prioriza los canales de mensajería que sus clientes usan, empezando por WhatsApp si el desarrollo no tiene coste. El núcleo (conversaciones, mensajes, asignación) se construye y prueba antes con el canal `simulator` (ADR-0025), así que el orden de canales reales no condiciona la arquitectura.

## Decisión
Orden de implementación tras el canal `simulator`:
1. **WhatsApp Business Platform (Cloud API de Meta)**.
2. **Telegram Bot API**.
3. **Email** (IMAP/SMTP genérico primero; proveedores con webhooks después).
4. **Widget web (live chat)**: posición pendiente de confirmar por Diego; recomendación: después de email, porque es sobre todo trabajo de frontend y el simulador ya cubre las pruebas de extremo a extremo que justificaban ponerlo primero.

Cada canal es un adaptador (ADR-0007): añadir uno nuevo (Instagram, Messenger, SMS u otro que aparezca) no cambia el núcleo.

## Costes en desarrollo (verificado el 2026-12-05 en la documentación oficial de Meta)
- **Acceso a la Cloud API:** sin coste; Meta aloja la API.
- **Mensajes de servicio** (respuestas libres dentro de la ventana de atención de 24 h abierta por el cliente): Meta volvió a cobrarlos por mensaje desde el **1 de octubre de 2026**, pero cada número de empresa tiene un **nivel gratuito de 1.000 mensajes de servicio entregados al mes**, que se reinicia cada mes. **Sin método de pago**, Meta entrega los mensajes del nivel gratuito y deja de entregar el resto. Para desarrollar y probar sobra.
- **Plantillas** (marketing, utilidad, autenticación; los mensajes que inicia la empresa): se cobran por mensaje según país y categoría. En desarrollo solo se usa la plantilla de prueba `hello_world` puntualmente.
- **No confirmado:** si el número de prueba que Meta da a las apps de desarrollo tiene condiciones distintas; revisarlo al integrar el canal (`docs/guides/channels/WHATSAPP_CLOUD_API.md`).
- Fuentes: [Precios de la plataforma](https://developers.facebook.com/documentation/business-messaging/whatsapp/pricing) (actualizada 2 dic 2026) y [actualizaciones de precios de mensajes de servicio](https://developers.facebook.com/documentation/business-messaging/whatsapp/pricing/non-template-messages). Los precios cambian a menudo: volver a verificarlos antes de producción.

## Notas por canal
- **WhatsApp**: Meta Business, número verificado y plantillas aprobadas para producción; ventana de 24 h; estados de entrega por webhook.
- **Telegram**: webhooks con `secret_token`; sin coste.
- **Email**: threading por `Message-ID`/`In-Reply-To`/`References`; HTML renderizado en iframe sandbox; SPF/DKIM/DMARC para salida.

## Consecuencias
- La matriz de capacidades (`docs/channels/CAPABILITIES.md`) sigue este orden.
- Fase 3 del roadmap: WhatsApp primero. Las credenciales de Meta se preparan antes (sesión 2 de `docs/guides/NEXT_STEPS.md`).
- Si el nivel gratuito de Meta desaparece o baja, Telegram pasa primero: no requiere cambios de arquitectura.
