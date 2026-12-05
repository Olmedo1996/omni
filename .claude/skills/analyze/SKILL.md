---
name: analyze
description: Comprueba la coherencia entre spec.md, plan.md y tasks.md de una feature y contra las ADR y reglas de CLAUDE.md (cobertura de requisitos, tareas huérfanas, contradicciones, tests que faltan). Solo lectura. Usar tras /plan-feature y antes de /implement-task.
argument-hint: <carpeta de la spec>
disable-model-invocation: true
---
Spec: $ARGUMENTS

No modifiques archivos. Lee `spec.md`, `plan.md`, `tasks.md`, `CLAUDE.md` y las ADR Accepted citadas.

Produce un informe con estas tablas:
1. **Cobertura**: cada requisito y criterio de aceptación de la spec → tareas que lo implementan → test que lo verifica. Marca los que no tienen tarea o test.
2. **Tareas huérfanas**: tareas que no responden a ningún requisito (posible funcionalidad no pedida).
3. **Contradicciones**: entre spec, plan y ADR (p. ej. el plan usa un lock en Go donde la ADR exige constraint).
4. **Reglas no negociables** de `CLAUDE.md`: tenant_id y `tx.WithTenant`, idempotencia, `InsertTx`, nada de red dentro de transacciones, límites de módulo, logs sin contenido. Para cada una: ✅ cubierta / ⚠️ dudosa / ❌ violada, con referencia.
5. **Orden y tamaño**: dependencias circulares, tareas > ~400 líneas, tareas que podrían ir en paralelo.

Clasifica cada hallazgo como CRÍTICO / ALTO / MEDIO / BAJO y propone el arreglo concreto. Termina con "Listo para implementar: sí/no".
