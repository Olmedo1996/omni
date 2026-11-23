---
name: concurrency-test
description: Escribe un test de integración Go que ejecuta N operaciones concurrentes contra PostgreSQL real (Testcontainers) y verifica invariantes de idempotencia o exclusión. Usar para duplicados, find-or-create, asignación y transiciones de estado.
argument-hint: <caso a probar, p.ej. "webhook duplicado crea un solo mensaje">
---
Caso: $ARGUMENTS

Escribe el test en el paquete `adapters/postgres` o `app` del módulo dueño, con build tag `integration`, siguiendo este patrón:

```go
//go:build integration

func TestConcurrent_<Caso>(t *testing.T) {
    ctx := context.Background()
    db := testdb.New(t)            // helper de platform: contenedor Postgres + migraciones
    svc := newServiceForTest(db)   // instancia real del caso de uso
    const n = 50

    start := make(chan struct{})
    var wg sync.WaitGroup
    errs := make(chan error, n)
    for i := 0; i < n; i++ {
        wg.Add(1)
        go func() {
            defer wg.Done()
            <-start                       // barrera: todos salen a la vez
            errs <- svc.Do(ctx, sameInput) // misma entrada → debe ser idempotente
        }()
    }
    close(start)
    wg.Wait()
    close(errs)

    for err := range errs { require.NoError(t, err) } // o permitir solo errores esperados (409)
    // Invariante: comprobar EN LA BASE DE DATOS
    require.Equal(t, 1, countRows(t, db, "messages", "provider_message_id = $1", id))
}
```

Requisitos:
- Verifica la invariante consultando la BD, no el valor devuelto.
- Comprueba también efectos secundarios (jobs encolados, eventos) = 1.
- Ejecuta con `go test -tags=integration -race -count=5 ./...<paquete> -run TestConcurrent_` para detectar intermitencias.
- Si el test pasa sin la protección (constraint/lock), el test no es bueno: quítala temporalmente y confirma que falla.
