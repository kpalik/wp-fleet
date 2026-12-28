#!/bin/sh
set -eu
cd "$(dirname "$0")"
exec docker compose -f compose.client.yaml run --build --rm --service-ports panel
