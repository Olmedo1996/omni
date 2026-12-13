# 0009 · Plan técnico

Spec: [spec.md](spec.md) · ADRs: 0003, 0007, 0025, 0040.

## Enfoque
Módulo `channels` nuevo, plano: paquete raíz (firma + evento) y sub-paquete `simulator` (proveedor + `Sender`). Sin `domain/app/adapters` porque aún no hay casos de uso ni persistencia (se crean con la 0010). Sin dependencias nuevas (`crypto/hmac`, `net/http`, `math/rand/v2`). Registro en `bootstrap.buildIntegrations` con `cfg.SimulatorEnabled`.

## Decisiones
- Firma `v1=` + hex para poder versionar el esquema.
- Aleatoriedad del desorden con `rand.NewPCG(seed)`: reproducible en tests y en k6.
- `Send` devuelve un `Result` por entrega (fallos de transporte incluidos); solo falla si el `ctx` termina.
- depguard `channels-providers` impide que otro módulo importe `channels/simulator`.

## Verificado al implementar
`golangci-lint` fijado (v2.15) no puede ejecutarse localmente con Go 1.27 (binario compilado con Go ≤1.26); el lint lo cubre CI. `make test-int` local usa `OMNI_TEST_PG_URL` (PostgreSQL 16 sin Docker); CI sigue con Testcontainers.
