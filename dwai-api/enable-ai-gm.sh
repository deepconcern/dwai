#!/bin/bash
set -euo pipefail

if [[ $# -ne 1 || -z $1 ]]; then
    printf 'Usage: %s <campaign UUID>\n' "$0" >&2
    exit 1
fi

if [[ -z ${DATABASE_URI:-} ]]; then
    env_file="$(dirname -- "${BASH_SOURCE[0]}")/.env"
    if [[ -f $env_file ]]; then
        source "$env_file"
    fi
fi

: "${DATABASE_URI:?Set DATABASE_URI or add it to the .env beside this script}"

assignment=$(psql --dbname="$DATABASE_URI" -XqAt -v ON_ERROR_STOP=1 \
    -v campaign_id="$1" <<'SQL'
UPDATE campaigns
SET gm_is_ai_controlled = true
WHERE id = :'campaign_id'::uuid
RETURNING json_build_object('campaignId', id, 'seat', 'gm')::jsonb;
SQL
)

if [[ -z $assignment ]]; then
    printf 'Campaign not found: %s\n' "$1" >&2
    exit 1
fi

printf '%s\n' "$assignment"
