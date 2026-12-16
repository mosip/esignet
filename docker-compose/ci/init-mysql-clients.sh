#!/bin/bash
# CI ONLY. Runs after init-mysql.sh, from the official MySQL image entrypoint, and registers the test
# clients. The rows are read from init.sql, the PostgreSQL seed, so both databases are tested with
# the same clients and there is one copy to maintain.
#
# The entrypoint may source this file, so everything runs in a subshell.
(
    set -euo pipefail

    clients=$(sed -n '/^INSERT INTO esignet\.client_detail/,/;[[:space:]]*$/p' /opt/init-postgres.sql)
    [ -n "$clients" ] || { echo "no client_detail rows found in init.sql" >&2; exit 1; }

    # Read the statements as PostgreSQL would: "name" is an identifier and a backslash is literal.
    # On MySQL the database takes the place of the esignet schema.
    {
        echo "SET SESSION sql_mode = CONCAT(@@sql_mode, ',ANSI_QUOTES,NO_BACKSLASH_ESCAPES');"
        sed 's/^INSERT INTO esignet\./INSERT INTO /' <<< "$clients"
    } | MYSQL_PWD="$MYSQL_ROOT_PASSWORD" mysql -uroot --default-character-set=utf8mb4 mosip_esignet
    echo "CI test clients registered"
)
