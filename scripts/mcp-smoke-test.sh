#!/usr/bin/env bash
# Smoke test do servidor MCP da balances-api usando apenas curl + jq.
# Requer a stack no ar (`make up`). Uso:
#   ./scripts/mcp-smoke-test.sh
#   MCP_URL=http://outro-host:5002/mcp ACCOUNT_ID=00000000-0000-4000-8000-000000000001 ORG_ID=org-1 ./scripts/mcp-smoke-test.sh
set -euo pipefail

MCP_URL="${MCP_URL:-http://localhost:5002/mcp}"
ACCOUNT_ID="${ACCOUNT_ID:-00000000-0000-4000-8000-000000000001}"
ORG_ID="${ORG_ID:-org-1}"

for bin in curl jq; do
  command -v "$bin" >/dev/null 2>&1 || { echo "erro: '$bin' não encontrado" >&2; exit 1; }
done

# Chama o endpoint e extrai o payload JSON do SSE (linhas "data: {...}").
rpc() {
  curl -fsS \
    -H 'Content-Type: application/json' \
    -H 'Accept: application/json, text/event-stream' \
    -X POST "$MCP_URL" \
    -d "$1" | sed -n 's/^data: //p'
}

fail() { echo "FAIL: $*" >&2; exit 1; }

echo "== MCP: $MCP_URL =="

echo "-- initialize"
init="$(rpc '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"smoke-test","version":"1"}}}')"
server="$(jq -r '.result.serverInfo.name // empty' <<<"$init")"
[ "$server" = "balances-api" ] || fail "serverInfo inesperado: $init"
echo "   servidor: $server $(jq -r '.result.serverInfo.version' <<<"$init") (protocolo $(jq -r '.result.protocolVersion' <<<"$init"))"

echo "-- tools/list"
tools="$(rpc '{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}')"
jq -e '.result.tools[] | select(.name == "get_account" and .annotations.readOnlyHint == true)' \
  <<<"$tools" >/dev/null || fail "get_account read-only não encontrada"
echo "   get_account presente e marcada como read-only"

echo "-- tools/call get_account($ACCOUNT_ID, $ORG_ID)"
call="$(rpc "{\"jsonrpc\":\"2.0\",\"id\":3,\"method\":\"tools/call\",\"params\":{\"name\":\"get_account\",\"arguments\":{\"account_id\":\"$ACCOUNT_ID\",\"org_id\":\"$ORG_ID\"}}}")"
jq -e '.result.isError != true' <<<"$call" >/dev/null || fail "chamada retornou erro: $(jq -c '.result.content' <<<"$call")"
account="$(jq -r '.result.content[0].text' <<<"$call")"
[ "$(jq -r '.account_id' <<<"$account")" = "$ACCOUNT_ID" ] || fail "account_id divergente: $account"
[ "$(jq -r '.org_id' <<<"$account")" = "$ORG_ID" ] || fail "org_id divergente: $account"
jq . <<<"$account"

echo
echo "OK: MCP respondeu initialize, tools/list e tools/call."
