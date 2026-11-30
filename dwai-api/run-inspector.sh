#!/bin/bash
set -euo pipefail

if [[ $# -ne 1 || ! $1 =~ ^[[:xdigit:]]{8}(-[[:xdigit:]]{4}){3}-[[:xdigit:]]{12}$ ]]; then
    printf 'Usage: %s <campaign UUID>\n' "$0" >&2
    exit 1
fi

: "${WORKER_API_KEY:?Set WORKER_API_KEY to the raw worker key}"
campaign_id=$1
export DWAI_MCP_ADDR="${DWAI_MCP_ADDR:-127.0.0.1:8080}"
cd -- "$(dirname -- "${BASH_SOURCE[0]}")"

go build -o /tmp/dwai-mcp-inspector ./cmd/mcp

/tmp/dwai-mcp-inspector &
mcp_pid=$!
trap 'kill "$mcp_pid" 2>/dev/null || true' EXIT

npx @modelcontextprotocol/inspector \
    --server-url "http://$DWAI_MCP_ADDR/mcp" \
    --transport http \
    --protocol-era modern \
    --header "Authorization: Bearer $WORKER_API_KEY" \
    --header "X-DWAI-Worker-Assignment: {\"campaignId\":\"$campaign_id\",\"seat\":\"gm\"}"
