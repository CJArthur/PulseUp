#!/bin/sh
set -eu

# Эта роль владеет таблицами клуба и не имеет прав суперпользователя.
psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname "$POSTGRES_DB" <<'SQL'
\getenv app_password APP_DB_PASSWORD
CREATE ROLE pulseup LOGIN PASSWORD :'app_password';
GRANT CONNECT ON DATABASE pulseup TO pulseup;
GRANT USAGE, CREATE ON SCHEMA public TO pulseup;
SQL
