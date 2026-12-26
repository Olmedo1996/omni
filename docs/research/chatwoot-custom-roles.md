# Roles a medida: cómo lo hace Chatwoot

> Fuente: la guía pública de Chatwoot («Manage team access control with flexible role-based permissions», actualizada el 14 de marzo de 2025) y su página de producto. La lógica de roles a medida de Chatwoot está en `enterprise/`, que no leemos: solo usamos lo que su documentación pública describe.

## Qué ofrece

- **Roles a medida**: un nombre, una descripción y un conjunto de permisos. Se crean en *Ajustes → Roles a medida* y se asignan a una persona desde *Ajustes → Agentes*.
- **Seis permisos**, combinables:
  - Gestionar todas las conversaciones de sus bandejas.
  - Gestionar las sin asignar y las propias.
  - Gestionar las conversaciones en las que participa (asignadas o donde escribió).
  - Gestionar contactos.
  - Ver informes.
  - Gestionar la base de conocimiento.
- Un rol a medida se apoya en el rol de agente: la persona tiene que estar en una bandeja para poder cambiarle el rol.
- Editar un rol cambia a todas las personas que lo tienen; borrarlo pide confirmación.

## Lo que no resuelve (o la guía no dice)

- No dice qué queda solo para administradores, ni qué pasa con las personas al borrar un rol.
- Los tres niveles de conversación se excluyen entre sí, pero la pantalla deja marcarlos juntos.
- Los permisos son gruesos: «Gestionar contactos» incluye borrar y exportar; no hay forma de dar respuestas predefinidas compartidas, SLA o fusionar contactos sin dar todo.
- No es parte de la edición comunitaria: en un Chatwoot propio solo están administrador y agente.

## Qué tomamos y qué mejoramos en omni

- Igual que Chatwoot: rol con nombre, descripción y permisos; asignado por persona; editar un rol cambia a todos.
- Mejor: el alcance de conversaciones es una sola opción (todas, sin asignar y propias, o donde participa), no tres casillas que chocan.
- Mejor: permisos más finos tomados de la lista que omni ya usa (por ejemplo fusionar o borrar contactos, aplicar SLA, respuestas compartidas), agrupados por área.
- Mejor: lo que puede dar más poder (personas, invitaciones, inicio de sesión, integraciones) queda solo para administradores, para que nadie pueda subirse de rol a sí mismo.
- Mejor: borrar un rol que alguien usa pide elegir a qué rol pasan esas personas, y queda en el registro de auditoría.
- Los tres roles de hoy (administrador, supervisor, agente) siguen como roles fijos.
