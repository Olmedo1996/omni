# ADR-0020 · Sesiones con cookie HttpOnly y CSRF

**Estado:** Accepted (Diego, 2026-12-05) · **Fecha:** 2026-11-23

## Contexto
Ver `docs/ARCHITECTURE.md`, `docs/TECH_STACK.md` y `docs/plan/03_ARQUITECTURA_ESCALA_SEGURIDAD.md`.

## Decisión
Sesiones de servidor con cookie `HttpOnly; Secure; SameSite=Lax` y protección CSRF. Tokens de API con hash y scopes para integraciones. Sin JWT en el navegador.

## Alternativas consideradas
JWT en localStorage (robo por XSS, revocación difícil).

## Consecuencias
A completar al pasar a Accepted (positivas, negativas, riesgos).

## Cómo se verifica
A completar (test, lint o revisión que comprueba que se cumple).
