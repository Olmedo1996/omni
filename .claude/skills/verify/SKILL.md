---
name: verify
description: Ejecuta todas las comprobaciones del proyecto (make check) y resume los fallos con su causa probable. Usar antes de dar una tarea por terminada o de abrir un PR.
---
1. Ejecuta `make check`. Si existe cambio en persistencia o en `internal/platform`, ejecuta también `make test-int` y `make test-race`.
2. Si todo pasa, dilo en una línea con el número de tests.
3. Si algo falla, agrupa por tipo (generación desactualizada, lint, typecheck, test) y para cada fallo da: archivo:línea, mensaje exacto, causa probable y arreglo propuesto.
4. Tras corregir, vuelve a ejecutar solo lo que falló; al final, `make check` completo una vez.
