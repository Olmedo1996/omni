# Unir contactos: cómo probarlo en local

> Estado en omni: spec 0037. Sin flag: nada cambia hasta que alguien une dos contactos.

Qué trae:

- **En la ficha del contacto**, para admins y supervisores: **Unir con otro contacto** abre un panel lateral. Buscas el otro contacto, ves los dos lado a lado (con **Intercambiar** para elegir cuál queda) y eliges, campo por campo, qué nombre, email y teléfono quedan. Debajo dice cuántas conversaciones, qué canales y cuántas notas pasan al contacto que queda.
- **Aviso de duplicado**: al guardar un email o teléfono que ya tiene otro contacto, aparece **Unir con ese contacto**.
- **El contacto unido** queda eliminado, sin email ni teléfono, y su enlace lleva al que quedó con el aviso «… se unió con este contacto el …».
- **Deshacer** durante 7 días desde el historial del contacto que quedó: el unido vuelve con sus datos, canales, notas y conversaciones.
- No se puede unir si los dos tienen una conversación abierta en la misma bandeja; si uno está bloqueado, el que queda queda bloqueado.

## Paso 0 · Preparar

1. `make dev` como siempre (aplica la migración nueva) y entra con `dev@omni.local` (admin de la empresa demo).
2. Para probar con conversaciones reales, levanta el simulador como en la guía de canales (`docs/guides/channels/`) y escribe desde dos números distintos: cada uno crea su contacto.

## Paso 1 · Unir desde la ficha

1. **Contactos** → **Nuevo contacto**: crea «Ana López» con email `ana@example.com`.
2. Crea otro, «Ana L.», con teléfono `+34600111222`, y copia la dirección de su ficha (la usarás en el paso 2).
3. Abre «Ana López» → **Unir con otro contacto**. En el buscador escribe `ana` y **Elegir** en «Ana L.». El contacto que estás viendo no aparece en la lista.
4. La tabla propone el teléfono de «Ana L.» (porque «Ana López» no tiene) y el resto de «Ana López». Marca el nombre «Ana L.» si quieres probar a cambiarlo.
5. **Unir contactos**: el panel se cierra, la ficha muestra el teléfono y el historial dice «Se unió con Ana L.».
6. En **Contactos** solo queda una de las dos; tampoco aparece en **Eliminados**.

## Paso 2 · El enlace del contacto unido

1. Abre la dirección de «Ana L.» que copiaste: te lleva a «Ana López» con el aviso «Ana L. se unió con este contacto el …».
2. Un agente que abra ese enlace también llega al contacto que quedó.

## Paso 3 · Deshacer

1. En la ficha de «Ana López», en **Historial**, la entrada «Se unió con Ana L.» tiene **Deshacer** → confirma.
2. Dice «Unión deshecha: Ana L. vuelve a ser un contacto aparte.». «Ana L.» vuelve con su teléfono y «Ana López» con lo que tenía.
3. Si mientras tanto otro contacto tomó ese teléfono, «Ana L.» vuelve sin él y el aviso lo dice.
4. Pasados 7 días (o si ya se deshizo) el botón desaparece; por API responde `409 merge_not_undoable`.

## Paso 4 · Aviso de duplicado

1. Crea «Carlos» con teléfono `+34600222333` y otro «Carlos R.» sin teléfono.
2. En «Carlos R.» escribe `+34600222333` y **Guardar**: dice «Ya hay otro contacto con ese email o teléfono.» con **Unir con ese contacto**.
3. Pulsa: se abre el panel con los dos ya elegidos y «Carlos R.» como el que queda.

## Paso 5 · Casos que no se unen

1. **Conversación abierta en la misma bandeja**: con el simulador, escribe desde dos números a la misma bandeja (las dos conversaciones abiertas). Al unir esos contactos, la vista previa dice «Los dos tienen una conversación abierta en … Resuelve una antes de unirlos.» y el botón queda deshabilitado. Resuelve una y vuelve a intentarlo.
2. **Bloqueado**: bloquea uno de los dos; la vista previa avisa y, al unir, el que queda queda bloqueado.
3. **Agentes**: con un agente, la ficha no muestra **Unir con otro contacto**.

## Pruebas automáticas

- Go: `OMNI_TEST_PG_URL=… go test -tags integration -run TestContactMerge ./internal/bootstrap/` (unir, deshacer, bloqueo, uniones cruzadas y mensajes durante la unión) y la suite de aislamiento `./tests/isolation/`.
- Web: `npx vitest run src/modules/contacts` en `web/apps/dashboard`.
- E2E: `e2e/contact-merge.spec.ts` (corre en CI).
