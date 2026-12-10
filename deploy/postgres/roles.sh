#!/bin/sh
# Crea el rol con el que corre la API. Lo ejecuta la imagen de Postgres la
# primera vez que inicializa el volumen (docker-entrypoint-initdb.d).
#
# hexal_app:
#   - puede iniciar sesión, nada más;
#   - no es superusuario ni tiene BYPASSRLS: Row Level Security le aplica;
#   - no es dueño de nada: no puede alterar ni borrar tablas.
# Los permisos sobre tablas los da la migración 00001 (ALTER DEFAULT PRIVILEGES).
#
# En producción hexal-infra hace lo mismo con una contraseña aleatoria.
set -eu

: "${HEXAL_APP_CLAVE:?falta HEXAL_APP_CLAVE}"

psql -v ON_ERROR_STOP=1 -v clave="$HEXAL_APP_CLAVE" --username "$POSTGRES_USER" --dbname "$POSTGRES_DB" <<'SQL'
CREATE ROLE hexal_app LOGIN PASSWORD :'clave'
    NOSUPERUSER NOBYPASSRLS NOCREATEDB NOCREATEROLE NOREPLICATION;
SELECT format('GRANT CONNECT ON DATABASE %I TO hexal_app', current_database()) \gexec
REVOKE ALL ON DATABASE :"DBNAME" FROM PUBLIC;
SQL
