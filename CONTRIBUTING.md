# Contribuir

1. Lee `docs/plan/00_LEEME_PRIMERO.md` y `CLAUDE.md`.
2. Toda feature no trivial empieza con una spec en `specs/` (`/spec` en Claude Code) y, si cambia la arquitectura, una ADR (`/adr`).
3. Una tarea = una rama = un PR pequeño con la plantilla. Ramas: `spec/NNNN-slug` (escribir una spec), `feat/NNNN-slug` (implementarla), `feat|fix|chore|docs/<modulo>-<desc>` (el resto). Títulos de PR descriptivos en Conventional Commits; detalle en `CLAUDE.md` → Git.
4. Commits con [Conventional Commits](https://www.conventionalcommits.org/).
5. `make check` debe pasar; si tocas persistencia, también `make test-int`.
6. Cambios de contratos (`contracts/`) y migraciones van en PR propios y se revisan antes de la implementación.
7. Lo que aportes se publica con la licencia de la carpeta: AGPL-3.0 en general y MIT en `web/apps/widget`. Al aceptar contribuciones externas se pedirá firmar un CLA (ver ADR-0027).
8. Una dependencia nueva tiene que pasar `make licenses`; si su licencia no está en `scripts/licenses/allowed.txt`, se revisa antes de agregarla.
