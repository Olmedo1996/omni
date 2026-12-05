# Chatwoot como referencia local

**Recomendación: sí, descárgalo, pero en una carpeta hermana (`~/code/chatwoot`), nunca dentro del repo de omni.** Se hace con `make chatwoot-ref`.

## Por qué tenerlo en local

- La documentación pública de Chatwoot describe *qué* hace; el código muestra *cómo* se comporta en los casos límite (duplicados, reintentos, asignación, ventanas de WhatsApp). Eso es justo lo que queremos mejorar.
- Claude puede buscar en 300 MB de código con `Grep` en segundos, sin gastar llamadas web ni adivinar.
- Fijar un tag (`git describe --tags`) hace que las notas de investigación sean verificables: cada hallazgo cita `ruta:línea @ vX.Y.Z`.

Ejemplo real (v4.20.2): Chatwoot deduplica los webhooks de WhatsApp con un lock en Redis (`SET NX EX`, `app/services/whatsapp/message_dedup_lock.rb`) con caducidad de un día. En omni la garantía la da PostgreSQL con un `UNIQUE` + `ON CONFLICT` (ver `docs/plan/02`), que no caduca ni depende de que Redis no pierda datos.

## Por qué fuera del repo

| Dentro del repo (submódulo o carpeta) | Carpeta hermana |
|---|---|
| Claude lo indexa y lo mezcla con tu código; búsquedas y contexto más ruidosos | Solo se consulta cuando lo pides (`/chatwoot-ref`) |
| Riesgo de copiar código por accidente o de subirlo a git | Imposible subirlo; Claude no puede editarlo (permisos `deny`) |
| Licencias mezcladas (MIT + `enterprise/` con licencia propia) dentro de un repo AGPL | Separación limpia |
| Pesa en cada clon de otros desarrolladores | Cada uno decide si lo descarga |

## Cómo queda conectado a Claude Code

`scripts/reference/chatwoot.sh` escribe en **tu** `.claude/settings.local.json` (ignorado por git):

```json
{
  "permissions": {
    "additionalDirectories": ["/home/tu-usuario/code/chatwoot"],
    "deny": ["Edit(//home/tu-usuario/code/chatwoot/**)", "Write(//home/tu-usuario/code/chatwoot/**)"]
  },
  "env": { "CHATWOOT_REF_DIR": "/home/tu-usuario/code/chatwoot" }
}
```

y añade una línea a tu `CLAUDE.local.md`. La ruta no se versiona porque cambia en cada máquina; la skill `.claude/skills/chatwoot-ref/SKILL.md` (sí versionada) la lee de `CHATWOOT_REF_DIR`.

Alternativa puntual sin configurar nada: `claude --add-dir ../chatwoot`.

## Cómo usarlo

```text
/chatwoot-ref asignación automática round-robin y qué pasa cuando el agente está offline
/chatwoot-ref ventana de 24 h de WhatsApp y envío de plantillas
```

O pídelo al subagente `researcher`: "Con /chatwoot-ref, haz el inventario funcional por módulo en docs/research/chatwoot-features.md" (tarea 0.3 del roadmap).

## Reglas

1. **Comportamiento, no código.** No se copia ni se traduce código de Chatwoot a Go. Se describe el comportamiento y se diseña de nuevo.
2. **`enterprise/` no se lee**: tiene otra licencia.
3. Las conclusiones van a `docs/research/`, con referencias `ruta:línea @ tag`.
4. Para actualizar: `make chatwoot-ref` (o `CHATWOOT_TAG=vX.Y.Z make chatwoot-ref` para una versión concreta).
