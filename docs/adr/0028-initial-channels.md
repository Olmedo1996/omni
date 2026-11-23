# ADR-0028 · Canales iniciales

**Estado:** Accepted (decidido por Diego, 2026-11-23) · **Fecha:** 2026-11-23

## Decisión
Orden de implementación tras el canal `simulator` (ADR-0025):
1. **Widget web (live chat)**: control total, base para probar todo el flujo.
2. **WhatsApp Business Platform (Cloud API de Meta)**.
3. **Email** (IMAP/SMTP genérico primero; proveedores con webhooks después).
4. **Telegram Bot API** (gratuita y sencilla; buen segundo canal "social").

## Notas por canal
- **WhatsApp**: la Cloud API la aloja Meta sin coste de acceso, pero Meta cobra por mensajes de plantilla iniciados por la empresa (marketing, utilidad, autenticación) según país y categoría; las respuestas a mensajes del cliente dentro de la ventana de atención de 24 h no se cobran. Requiere cuenta de Meta Business, número verificado y plantillas aprobadas. **Verificar precios y reglas vigentes en la documentación oficial de Meta antes de implementar**; los modelos de precio han cambiado varias veces.
- **Email**: threading por `Message-ID`/`In-Reply-To`/`References`; HTML renderizado en iframe sandbox; SPF/DKIM/DMARC para salida.
- **Telegram**: webhooks con `secret_token`; sin coste.

## Consecuencias
La matriz de capacidades (`docs/channels/CAPABILITIES.md`) se crea con estos cuatro canales + simulador.
