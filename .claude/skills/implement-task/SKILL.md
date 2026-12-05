---
name: implement-task
description: Implementa una única tarea de un tasks.md, con tests y verificación completa. Usar cuando el usuario pide implementar la tarea N de una spec.
argument-hint: <carpeta-spec> <número de tarea>
disable-model-invocation: true
---
Argumentos: $ARGUMENTS  (carpeta de la spec y número de tarea)

1. Lee `spec.md`, `plan.md` y la tarea en `tasks.md`. Lee `CLAUDE.md` del área (internal/ o web/).
2. Comprueba que las dependencias de la tarea están hechas. Si no, detente y avisa.
3. Crea la rama si no estás en una: `git switch -c feat/NNNN-slug` (mismo slug que la carpeta de la spec).
4. Indica en 5 líneas qué vas a cambiar y qué queda fuera de alcance.
5. Si la tarea toca idempotencia, concurrencia o transiciones de estado: escribe primero el test que falla y ejecútalo para ver que falla.
6. Implementa el cambio mínimo completo. Solo en el alcance permitido.
7. Ejecuta `make check` (y `make test-int` si tocaste persistencia). Itera hasta que pase.
8. Lanza el subagente `reviewer` sobre el diff y corrige los hallazgos confirmados.
9. Marca la tarea como `[estado: done]` en tasks.md y haz commit con Conventional Commits.
10. Informa con el formato de CLAUDE.md. No abras PR salvo que te lo pidan.
