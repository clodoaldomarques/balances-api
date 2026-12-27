# MCP (Model Context Protocol) — piloto read-only

Este serviço expõe um **servidor MCP** para que clientes de IA (Claude Desktop,
Cursor, Claude Code, agentes) consultem contas de saldo sem precisar conhecer o
contrato REST.

> Estado: **piloto somente-leitura**. Nenhuma operação de escrita (criação de
> conta, limites, status ou lançamentos) está exposta por MCP.

## Onde fica

| Item | Valor |
|---|---|
| Endpoint | `POST /mcp` (mesma porta da API, `APP_PORT`) |
| Transporte | Streamable HTTP, modo **stateless** |
| Autenticação | **nenhuma ainda** — ver [Segurança](#segurança) |

O modo stateless não mantém estado de sessão nem exige `Mcp-Session-Id`. O
`initialize` continua existindo e negocia a versão do protocolo; qualquer
réplica pode responder qualquer requisição, então o Deployment no Kubernetes
**não precisa de session affinity**.

## Arquitetura

O MCP é só mais um *inbound adapter*, exatamente como o HTTP:

```text
cmd/main.go (composition root)
        │
        ├── internal/adapters/inbound/http/**  ──► ports.AccountsUseCase
        ├── internal/adapters/inbound/mcp      ──► ports.AccountsUseCase
        │
        └── internal/adapters/outbound/mysql   ──► ports.AccountRepository
```

O adapter MCP não contém regra de negócio: ele traduz a chamada da ferramenta
para `GetAccount` e devolve o resultado. A validação de domínio continua no
core.

## Ferramenta exposta

### `get_account`

| Campo | Tipo | Obrigatório | Descrição |
|---|---|---|---|
| `account_id` | string UUID | sim | identificador UUID canônico da conta (aceito em maiúsculas/minúsculas, normalizado para minúsculas; UUID nulo rejeitado) |
| `org_id` | string | sim | organização dona da conta |

Saída estruturada:

```json
{
  "account_id": "00000000-0000-4000-8000-000000000001",
  "org_id": "TN-12345678",
  "program_id": 401,
  "status": "active",
  "version": 1,
  "limits": { "max_limit": "100", "total_limit": "100", "overdraft_limit": "50" },
  "balances": { "available": "100", "savings": "100", "blocked": "100" },
  "created_at": "2026-01-02T03:04:05Z",
  "updated_at": "2026-01-02T03:04:05Z"
}
```

Valores monetários são strings decimais, para não perder precisão no trânsito
JSON. Valores inválidos, nulos, numéricos ou ausentes de `account_id` retornam
erro da ferramenta (`isError: true`) sem chamar o caso de uso. A ferramenta é
marcada com `readOnlyHint: true` e `openWorldHint: false`; o servidor continua
somente-leitura, stateless e sem autenticação própria.

## Como testar

### Teste automatizado (sem subir a stack)

```bash
go test ./internal/adapters/inbound/mcp/...
go test ./internal/adapters/inbound/http/server/...
```

O primeiro usa o transporte in-memory do SDK; o segundo sobe um `httptest` com
o mesmo wiring do `cmd/main.go` e chama a ferramenta por HTTP.

### Smoke test contra a stack no ar

```bash
make up
make mcp-smoke
```

O script (`scripts/mcp-smoke-test.sh`) usa `curl` + `jq` para executar uma
sessão MCP completa — `initialize`, `tools/list` e `tools/call` — e valida a
conta semeada em `scripts/sql/init.sql` (`00000000-0000-4000-8000-000000000001` / `org-1`). Ele aceita endpoint,
conta e organização por variável de ambiente:

```bash
MCP_URL=http://localhost:5002/mcp ACCOUNT_ID=00000000-0000-4000-8000-000000000001 ORG_ID=org-1 make mcp-smoke
```

### Com um cliente MCP

Com o serviço rodando, aponte um cliente para `http://localhost:5002/mcp`.

No **VS Code** (Copilot em modo agente), crie `.vscode/mcp.json`:

```json
{
  "servers": {
    "balances-api": {
      "type": "http",
      "url": "http://localhost:5002/mcp"
    }
  }
}
```

No **Cursor**, use `~/.cursor/mcp.json` (ou `.cursor/mcp.json` no projeto):

```json
{
  "mcpServers": {
    "balances-api": {
      "url": "http://localhost:5002/mcp"
    }
  }
}
```

No **Claude Code**:

```bash
claude mcp add --transport http balances-api http://localhost:5002/mcp
```

O **MCP Inspector** também funciona contra o mesmo endpoint, mas exige Node.js
(`npx @modelcontextprotocol/inspector`).

Exemplo mínimo em Go (mesmo cliente usado no smoke test manual):

```go
client := mcp.NewClient(&mcp.Implementation{Name: "dev", Version: "v0.0.1"}, nil)
session, err := client.Connect(ctx, &mcp.StreamableClientTransport{
	Endpoint:             "http://localhost:5002/mcp",
	DisableStandaloneSSE: true,
}, nil)
if err != nil {
	log.Fatal(err)
}
defer session.Close()

res, err := session.CallTool(ctx, &mcp.CallToolParams{
	Name:      "get_account",
	Arguments: map[string]any{"account_id": "00000000-0000-4000-8000-000000000001", "org_id": "TN-12345678"},
})
```

Você também pode usar o **MCP Inspector** contra o mesmo endpoint para listar e
chamar a ferramenta pela UI.

## Segurança

O piloto **não tem autenticação própria**: o `/mcp` herda o mesmo nível de
exposição da API REST atual, que também não tem auth. Antes de qualquer uso fora
do ambiente local:

1. **Autenticar o cliente** e derivar `org_id` do token/principal, **nunca** do
   argumento enviado pelo modelo. O campo `org_id` existe no piloto apenas para
   manter o contrato explícito.
2. Para MCP remoto, usar **OAuth 2.1** (resource server + protected resource
   metadata) ou um gateway que valide o token e injete a identidade.
3. **Auditar toda chamada de ferramenta** (quem, qual tool, argumentos,
   resultado). O interceptor de log HTTP foi configurado para pular `/mcp`
   porque ele trunca corpos acima de 5 KB; a auditoria de MCP deve ser feita no
   adapter ou via middleware próprio.
4. Antes de expor escritas: aprovação humana, idempotência (especialmente em
   `process_entry`) e limites de taxa.
5. Não confiar em descrições de ferramentas nem em saídas como instruções
   (prompt injection). O servidor decide, o modelo apenas propõe.
