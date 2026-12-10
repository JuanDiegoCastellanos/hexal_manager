-- Base de la base de datos: extensiones y permisos del rol de la aplicación.
--
-- El rol hexal_app lo crea la infraestructura (deploy/postgres/roles.sh en
-- desarrollo, hexal-infra en producción), no esta migración: crear roles exige
-- privilegios que el dueño del esquema no debe tener.

-- +goose Up
-- +goose StatementBegin
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'hexal_app') THEN
        RAISE EXCEPTION 'falta el rol hexal_app: créalo antes de migrar (ver deploy/postgres/roles.sh)';
    END IF;
    IF (SELECT rolsuper OR rolbypassrls FROM pg_roles WHERE rolname = 'hexal_app') THEN
        RAISE EXCEPTION 'hexal_app no puede ser superusuario ni tener BYPASSRLS: Row Level Security dejaría de aplicar';
    END IF;
END
$$;
-- +goose StatementEnd

-- Correos sin distinguir mayúsculas.
CREATE EXTENSION IF NOT EXISTS citext;

-- Nadie crea objetos en public salvo el dueño (Postgres 15+ ya lo hace así;
-- se deja explícito por si la base viene de otra versión).
REVOKE CREATE ON SCHEMA public FROM PUBLIC;
GRANT USAGE ON SCHEMA public TO hexal_app;

-- Toda tabla o secuencia que cree el dueño queda usable por la app, pero solo
-- con DML: hexal_app nunca puede alterar, truncar ni borrar tablas.
ALTER DEFAULT PRIVILEGES IN SCHEMA public
    GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO hexal_app;
ALTER DEFAULT PRIVILEGES IN SCHEMA public
    GRANT USAGE, SELECT ON SEQUENCES TO hexal_app;
ALTER DEFAULT PRIVILEGES IN SCHEMA public
    GRANT EXECUTE ON FUNCTIONS TO hexal_app;

-- +goose Down
ALTER DEFAULT PRIVILEGES IN SCHEMA public REVOKE EXECUTE ON FUNCTIONS FROM hexal_app;
ALTER DEFAULT PRIVILEGES IN SCHEMA public REVOKE USAGE, SELECT ON SEQUENCES FROM hexal_app;
ALTER DEFAULT PRIVILEGES IN SCHEMA public REVOKE SELECT, INSERT, UPDATE, DELETE ON TABLES FROM hexal_app;
REVOKE USAGE ON SCHEMA public FROM hexal_app;
DROP EXTENSION IF EXISTS citext;
