-- Se ejecuta solo la primera vez que se crea el volumen de PostgreSQL (desarrollo).
CREATE EXTENSION IF NOT EXISTS vector;
CREATE EXTENSION IF NOT EXISTS pg_trgm;
CREATE EXTENSION IF NOT EXISTS citext;

-- Base separada para tests de integración manuales (Testcontainers usa contenedores propios).
CREATE DATABASE omni_test OWNER omni;

-- Usuario de SOLO LECTURA para que Claude inspeccione esquema y ejecute EXPLAIN (make db-shell-ro).
CREATE ROLE omni_ro LOGIN PASSWORD 'omni_ro';
GRANT CONNECT ON DATABASE omni TO omni_ro;
GRANT USAGE ON SCHEMA public TO omni_ro;
GRANT SELECT ON ALL TABLES IN SCHEMA public TO omni_ro;
ALTER DEFAULT PRIVILEGES FOR ROLE omni IN SCHEMA public GRANT SELECT ON TABLES TO omni_ro;
