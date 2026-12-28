#!/bin/sh
set -eu
cd "$(dirname "$0")"
if [ ! -d operator-backups ]; then
    mkdir -m 2770 operator-backups
fi
if [ "$(uname -s)" = Linux ]; then
    if [ -L operator-backups ]; then echo "Katalog kopii nie może być symlinkiem."; exit 1; fi
    chmod g+rws operator-backups
    export FLEET_EXPORT_GID="$(stat -c %g operator-backups)"
fi
exec docker compose -f compose.client.yaml run --build --rm --service-ports panel
