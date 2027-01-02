# 0071 · Primeros pasos de una empresa

**Estado:** Approved · **Módulo dueño:** onboarding (web, nuevo) · **Fecha:** 2027-01-02

## 1. Problema
Quien crea una empresa en omni llega a una bandeja vacía sin saber por dónde empezar: conectar un canal, invitar al equipo, armar equipos o guardar respuestas están en Ajustes, sin un orden sugerido. Es uno de los puntos que Diego dejó para después de las llamadas (2026-12-30). La [investigación](../../docs/research/chatwoot-onboarding.md) resume cómo lo hace Chatwoot v4.21.0.

## 2. Objetivos / No objetivos
**Objetivos**
1. **Ajustes → Primeros pasos** (administradores): conectar un canal, invitar al equipo, armar equipos, guardar respuestas rápidas y, opcional, conectar la IA. Cada paso se marca solo según lo que la empresa ya tiene, con un enlace a donde se hace y el avance («2 de 4 pasos listos»).
2. En la bandeja, mientras la empresa no tenga ningún canal, un enlace a los primeros pasos para los administradores.

**No objetivos**
- Redirigir o bloquear el panel hasta terminar: el administrador elige el orden.
- Recorridos con globos sobre la interfaz.
- Pasos para agentes: no pueden cambiar los ajustes.

## 3. Actores, tenant y permisos
Solo administradores de la empresa activa; los datos son las listas que ya leen (bandejas, miembros, invitaciones, equipos, respuestas, proveedores de IA).

## 4. Flujos
1. El administrador crea la empresa y abre la bandeja: ve «¿Recién empiezas? Mira los primeros pasos…».
2. En **Primeros pasos** ve «0 de 4 pasos listos» y pulsa **Empezar** en **Conecta un canal**.
3. Al volver, el paso está marcado y su botón dice **Ver**.

## 5. Reglas
- Un paso está hecho cuando la empresa lo tiene: al menos una bandeja sin archivar, dos personas o una invitación pendiente, un equipo, una respuesta rápida, un proveedor de IA.
- La IA no cuenta en el avance: es opcional.

## 6. Concurrencia e idempotencia
Solo lecturas.

## 7. Contratos
Sin cambios en la API: usa las listas que ya existen.

## 8. Datos
Sin cambios.

## 9. UX
- Lista numerada con un círculo o un tilde por paso, título, descripción y **Empezar** o **Ver**.
- Entrada **Primeros pasos** arriba del grupo **Empresa** en Ajustes.

## 10. Observabilidad y auditoría
Nada nuevo.

## 11. Tests
- Dominio: cada paso según las cantidades, la IA opcional, lo que carga sin marcar.
- Página: el avance y el enlace de cada paso; el enlace de la bandeja sin canales.

## 12. Criterios de aceptación
- [ ] Dada una empresa nueva, cuando el administrador abre Primeros pasos, entonces ve los 5 pasos sin marcar y «0 de 4 pasos listos».
- [ ] Dada una empresa con un canal, el paso del canal aparece marcado y la bandeja ya no muestra el enlace.

## 13. Rollout
Directo.

## 14. Clarificaciones
- P: ¿Marcar los pasos a mano o guardar el avance? → R: no: se leen de la empresa, así nunca quedan desfasados ni necesitan una tabla.
- P: ¿Un paso de horario de atención? → R: no por ahora: el horario es por bandeja y opcional.

## 15. Preguntas abiertas
Ninguna.

## 16. Notas de implementación
- Módulo web nuevo `onboarding`, que usa las raíces de `inboxes`, `tenancy`, `teams`, `replies` y `ai`. Se exportaron `useReplies`, `useAiProviders` y `useCompanyInvitations` desde sus raíces.
- Para probar: [guía de primeros pasos](../../docs/guides/onboarding/README.md).
