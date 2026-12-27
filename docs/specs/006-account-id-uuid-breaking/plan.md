# Plano de Implementação: Migração do `account_id` de numérico para UUID em todo o ecossistema — `balances-api`

**Branch**: `006-account-id-uuid-breaking` | **Data**: 2026-12-27 | **Repo**: `github.com/clodoaldomarques/balances-api`

**Entrada**: [spec.md](spec.md), `docs/specs/constitution.md`, `docs/platform.md`, `docs/mcp.md`, `api/openapi.yaml`, `README.md`, `scripts/sql/init.sql`, `scripts/k8s/app-configmap.yaml`, `scripts/mcp-smoke-test.sh`, specs `001`–`005`, e os documentos/código dos repositórios irmãos `balances-worker`, `ledger-worker`, `ledger-events`, `infra-local` e `authorizer-api`.

**Nota**: este plano descreve o trabalho a executar. `[x]` em `tasks.md` só é marcado após a implementação real e a verificação correspondente.

## Resumo

A implementação substitui `account_id` numérico (`int64`/`bigint`) por UUID canônico (`string` em `8-4-4-4-12`, aceito em qualquer caixa na entrada, normalizado para minúsculas na saída/armazenamento e com UUID nulo rejeitado) em todo o ecossistema: `balances-api` (domínio, portas, aplicação, HTTP, MCP, MySQL e SNS), `balances-worker`, `ledger-worker`, `ledger-events`, scripts/seed/dados locais de `infra-local` e documentação/contratos. A mudança é breaking total, sem parsing dual, fallback numérico, janela de compatibilidade ou migração de dados; o schema local é entregue por `scripts/sql/init.sql`, ConfigMaps e DDL de referência atualizados (`VARCHAR(36)`), com seed fixo `00000000-0000-4000-8000-000000000001` / `org-1`. Os contratos expostos sobem para `4.0.0` (`balances-api`) e `2.0.0` (`ledger-events`), enquanto os workers mantêm `v2.1.0` e `v1.1.0`. As specs históricas `001`–`005` permanecem congeladas e o plano/specs do `authorizer-api` são atualizados documentalmente para o contrato UUID do `card-api` externo e do `balances-api`.

## Contexto Técnico

- **Linguagem/Versão**: Go `1.26.1` em `balances-api`, `balances-worker`, `ledger-worker` e `ledger-events` (`go.mod` de cada repo).
- **Dependências principais**:
  - `balances-api`: `core-sdk v0.8.7` (com `replace` local para `../core-sdk` em desenvolvimento), `echo/v4 v4.16.0`, `go-playground/validator v9.31.0+incompatible`, `google/uuid v1.6.0`, `shopspring/decimal v1.5.0`, `go-sql-driver/mysql v1.10.1`, `golang/mock v1.6.0`.
  - `balances-worker`: `core-sdk v0.9.0`, `aws-sdk-go-v2 v1.43.6` / `service/sqs v1.46.6`, `google/uuid v1.6.0`, `testify v1.12.1`, `go.uber/mock v0.6.0`.
  - `ledger-worker`: `core-sdk v0.8.8`, `echo/v4 v4.16.0`, `validator v9.31.0+incompatible`, `google/uuid v1.6.0`, `shopspring/decimal v1.5.0`, `sony/gobreaker v1.0.0`, `testify v1.12.1`, `go.uber/mock v0.6.0`.
  - `ledger-events`: `core-sdk v0.9.0`, `echo/v4 v4.16.0`, `validator v9.31.0+incompatible`, `google/uuid v1.6.0`, `shopspring/decimal v1.5.0`, `go-sql-driver/mysql v1.10.1`, `go-sqlmock v1.5.2`, `sony/gobreaker v1.0.0`, `testify v1.12.1`, `go.uber/mock v0.6.0`.
  - **Nenhuma biblioteca nova é necessária**: `github.com/google/uuid v1.6.0` já é dependência direta dos quatro módulos.
- **Armazenamento**: MySQL 8 nos bancos `balances` (`accounts`, `entries`, `daily_balances`) e `ledger` (`event`, `entry`). As colunas `account_id` passam de `bigint` para `varchar(36)`, preservando PKs/índices existentes (`accounts(account_id)`, `daily_balances(date, account_id, org_id)`, `idx_event_org_created_at`). Não há migrations novas; `scripts/sql/migrations/001` e `002` do `balances-api` são histórico preservado.
- **Autenticação/isolamento**: rotas de negócio atrás do Kong com `x-tenant`/JWT (`auth.GetTenant` no `balances-api`, `shared.GetHeaders` no `ledger-events`), isolamento por `org_id` derivado do tenant; MCP local sem autenticação própria (piloto somente-leitura/stateless). Nada disso muda; o UUID não substitui autenticação.
- **Mensageria/integrações**: AWS SNS/SQS via LocalStack (`balances-sns-topic` → workers; `events-sns-topic` no `ledger-events`); `ledger-worker` chama `POST /v1/ledger/events` via HTTP; `balances-worker` projeta `daily_balances`; `authorizer-api` (documental) consome `card-api` externo e `balances-api`.
- **Testes**: `go test ./...` com `testify`, `go.uber/mock`, fakes in-memory e `httptest` (handlers/adapters); `go-sqlmock` no `ledger-events`; testes herméticos, sem Docker/LocalStack/MockServer obrigatórios. `make test` do `balances-api` abre navegador de cobertura e não deve ser usado na verificação não interativa.
- **Mocks**: `internal/core/.../ports/mock.go` gerados por `go generate`/mockgen (GoMock) em `balances-api`, `balances-worker`, `ledger-worker` e `ledger-events`; devem ser conferidos se a assinatura das portas mudar (`AccountID string`).
- **Plataforma alvo**: containers Docker Compose local e deploy Kubernetes/Minikube via `make apply`/`make up`; Kong como gateway; scripts `scripts/k8s/*.yaml` e `scripts/sql/init.sql` alimentam o ambiente local.
- **Restrições**:
  - `docs/specs/constitution.md`: `internal/core/**` não importa adapters, infra, SDK de nuvem, Echo, `config`, `database/sql` nem driver MySQL; `cmd/main.go` é a única raiz de composição; `make arch-check` precisa passar.
  - `AGENTS.md`/workspace: repositórios independentes; rodar comandos dentro de cada projeto; não commitar segredos/artefatos gerados; `make test` do `balances-api` evita navegador.
  - Refinamento: breaking total, sem dual parsing/fallback, sem migração de dados, sem novas migrations, UUID fixo local, big-bang coordenado.
- **Escopo neste repo**: `balances-api` é o contrato central; além dele, o mesmo plano coordena mudanças em `balances-worker`, `ledger-worker`, `ledger-events`, `infra-local` (k6, Kong README, Postman regenerado) e documentos do `authorizer-api`. O `card-api` é externo e apenas documentado.

## Verificação da Constituição

*GATE: aplicado antes da implementação e reavaliado no fechamento.*

| Princípio (de `docs/specs/constitution.md`) | Situação planejada | Evidência alvo neste repo |
|---|---|---|
| Regra de dependência: core não depende de adapters/infra/SDK/Echo/`config`/SQL | Passa (inalterado) | Helper de UUID em `internal/core/accounts/domain` usa apenas `github.com/google/uuid` (biblioteca permitida); nenhuma importação proibida em `internal/core/daily/**`; `make arch-check` verde |
| Portas: `AccountsUseCase`, `AccountRepository`, `AccountEventPublisher`, `HealthChecker` permanecem em `internal/core/accounts/ports` | Passa | Portas atualizadas apenas no tipo `AccountID` (`int64` → `string`) em `internal/core/accounts/ports/*.go`; `Event` permanece no domínio com `AccountID string` |
| Composição: `cmd/main.go` é o único lugar que conhece adapters e `config`; handlers não constroem adapters/`NewService` | Passa (inalterado) | Nenhum construtor novo fora de `cmd/` e dos adapters; `scripts/check-architecture.sh` sem violação |
| Validação: `go test ./...`, `go build ./...`, `go vet ./...`, `make arch-check` | Passa | Suíte atualizada cobrindo UUID válido/maiúsculo/nulo/numérico/malformado/ausente em domínio, aplicação, handlers, MySQL, MCP e SNS; `make arch-check` verde |
| Comportamentos congelados das specs `001`–`005` (regras de saldo/limite/status, idempotência, período/série diária, `r.ctx` na transação, envelope SNS, health) | Passa (com exceção autorizada do tipo de `account_id`) | Apenas o tipo/validação de `account_id` muda; demais regras e assinaturas preservadas; specs `001`–`005` intocadas |
| Desvios registrados: `tracer`/`logger` no caso de uso e `Commit` sem tratamento permanecem | Passa (inalterado) | Nenhuma refatoração fora do escopo; `logs`/spans apenas tratam `account_id` como string |

## Estrutura do Projeto

### Documentação (esta funcionalidade, neste repo)

```text
docs/plan/006-account-id-uuid-breaking/
└── refinement.md          # permanece em docs/plan até o fim do sdd-implement

docs/specs/006-account-id-uuid-breaking/
├── spec.md
├── plan.md
└── tasks.md
```

### Código-fonte alvo

```text
balances-api/
├── internal/core/accounts/domain/
│   ├── account.go                    # AccountID string
│   ├── entry.go                      # Entry.AccountID string
│   ├── events.go                     # eventos create/update/process_entry com AccountID string
│   ├── account_id.go                 # NOVO: helper Parse/Normalize (google/uuid, rejeita uuid.Nil)
│   └── account_test.go               # casos UUID válido/maiúsculo/nulo/numérico
├── internal/core/accounts/ports/
│   ├── inbound.go / outbound.go      # assinaturas com accountID string
│   └── mock.go                       # regenerar/a confirmar mocks
├── internal/core/accounts/application/
│   ├── service.go                    # recebe/repassa AccountID string
│   ├── service_test.go
│   └── ports_contract_test.go
├── internal/core/daily/domain/balance.go     # AccountID string
├── internal/core/daily/application/service.go # AccountID string
├── internal/core/daily/application/retrieve_balance_test.go
├── internal/adapters/inbound/http/accounts/
│   ├── types.go                      # DTOs AccountID string, validação UUID ERR0002
│   ├── handler.go                    # path accountID parse UUID ERR0001; respostas string
│   └── handler_test.go
├── internal/adapters/inbound/http/daily/
│   ├── types.go / handler.go         # query account_id obrigatório UUID; ERR0002/ERR0001
│   └── handler_test.go
├── internal/adapters/inbound/http/server/
│   ├── server.go                     # sem mudança de contrato (se necessário repassa accountID)
│   ├── daily_test.go / mcp_test.go   # fixtures UUID
├── internal/adapters/inbound/mcp/
│   ├── server.go                     # get_account account_id string UUID; isError
│   └── server_test.go
├── internal/adapters/outbound/mysql/
│   ├── service.go / tables.go / daily.go # queries e scan de account_id string
│   └── daily_test.go
├── internal/adapters/outbound/sns/service.go  # publica eventos com AccountID string
├── api/openapi.yaml                  # versão 4.0.0; account_id string/uuid; exemplos UUID
├── scripts/sql/init.sql              # schema VARCHAR(36) + seed UUID
├── scripts/sql/ddl_create_database.sql # DDL de referência VARCHAR(36) (DC1)
├── scripts/k8s/app-configmap.yaml    # schema.sql VARCHAR(36)
├── scripts/mcp-smoke-test.sh         # ACCOUNT_ID UUID fixo como string
├── docs/mcp.md                       # contrato MCP com string UUID
├── docs/platform.md                  # nota de schema Uuid (se aplicável)
├── docs/model/03 - C4 - Domain.puml  # AccountID : string + owner/source/revisado
└── README.md                         # release v4.0.0, exemplos UUID

balances-worker/
├── internal/core/daily/domain/{balance.go,events.go} # AccountID string + helper
├── internal/core/daily/application/service.go        # valida/normaliza UUID
├── internal/adapters/inbound/sqs/{types.go,service.go,consumer.go} # account_id string UUID
├── internal/adapters/outbound/mysql/{service.go,tables.go}         # VARCHAR(36)/string
├── internal/adapters/inbound/http/server/server_test.go            # fixtures
├── scripts/sql/init.sql               # schema + seed UUID
├── scripts/docker/localstack/event.json # payload UUID
└── testes *_test.go dos pacotes acima

ledger-worker/
├── internal/core/ledger/domain/{event.go,account_id.go} # AccountID string + validação
├── internal/core/ledger/application/service.go          # valida/normaliza UUID
├── internal/adapters/inbound/sqs/{types.go,consumer.go} # account_id string; inválido = mensagem inválida
├── internal/adapters/outbound/ledger-api/{types.go,ledger_events.go} # envia account_id string
├── scripts/docker/localstack/event.json # payload UUID
└── testes *_test.go dos pacotes acima

ledger-events/
├── internal/core/ledger/domain/{event.go,filter.go,account_id.go} # AccountID string/*string + validação
├── internal/adapters/inbound/http/ledger/{request.go,list_request.go,response.go} # UUID string / 400 message
├── internal/adapters/outbound/mysql/{type.go,repository.go}       # VARCHAR(36)/string
├── internal/adapters/outbound/sns/{types.go,service.go}           # account_id string UUID
├── api/openapi.yaml                   # versão 2.0.0; account_id string/uuid; 400 exemplos
├── scripts/sql/init.sql               # event.account_id VARCHAR(36)
├── scripts/k8s/configmap.yaml         # schema.sql VARCHAR(36)
├── docs/model/03 - C4 - Domain.mmd    # AccountID string
├── docs/model/05 - DER.mmd            # account_id varchar(36)
├── docs/model/README.md               # owner/source/revisado
├── README.md                          # release v2.0.0 e exemplos UUID
└── testes *_test.go dos pacotes acima

infra-local/
├── minikube/k6/configmap.yaml         # TEST_ACCOUNT_ID UUID fixo string; sem Number(...)
├── minikube/kong/README.md            # exemplos account_id UUID
└── scripts/postman/                   # regenerar dist/ a partir dos OpenAPIs atualizados

authorizer-api/
├── docs/plan/001-autorizacao-de-transacao/refinement.md # DC4/DC8 com account_id UUID
└── docs/specs/001-autorizacao-de-transacao/{spec.md,plan.md,tasks.md} # contrato UUID (DC2)
```

## Decisões de Implementação

| Decisão | Justificativa |
|---|---|
| Representar `account_id` como `string` canônica em domínio, portas, DTOs, eventos e persistência, em vez de `uuid.UUID` | Delegado pelo refinamento ao `sdd-plan`; mantém JSON/MySQL diretos, evita custom `MarshalJSON`/`SQL` em todos os adapters e é consistente com `correlation_id`/`event_id`/`org_id` já tratados como `string` no ecossistema. `github.com/google/uuid v1.6.0` já está no `go.mod` dos quatro módulos. |
| Validar/normalizar com helper único por serviço usando `uuid.Parse` + rejeição de `uuid.Nil` + `.String()` (minúsculas); entradas inválidas viram erro conforme a convenção de cada borda | Atende FR-001/FR-002 (canônico, case-insensitive, minúsculo, nulo rejeitado) sem parsing dual nem fallback numérico; evita divergência entre HTTP, MCP, SQS e `ledger-events`. |
| `account_id` em `POST /v1/balances/accounts` obrigatório no DTO (`ERR0002` se ausente/inválido/nulo/numérico), sem geração no servidor; path `/accounts/{accountID}` inválido → `ERR0001`; `GET /v1/balances/daily` ausente/vazio → `ERR0002` e inválido/nulo/numérico → `ERR0001` | Mantém a convenção atual de erros (`D11`, `FR-017`) e separa validação de campo (DTO) de parsing de path/query. |
| No `ledger-events`, campo `account_id` ausente ou inválido/nulo/numérico em `POST`/`GET` retorna `400 {"message":"account_id must be a valid UUID"}`, inclusive quando omitido | Delegado pelo refinamento ao `sdd-plan`; mensagem única e determinística exigida por `D11`/`FR-010`/`FR-011`, compatível com o `MapError` atual (`shared/erros.go`). |
| Em `balances-api`, `balances-worker` e `ledger-worker`, eventos/mensagens com `account_id` inválido/nulo/numérico/ausente são rejeitados como mensagem inválida no respectivo consumidor/caso de uso, sem projeção/repasse nem fallback | Atende `RN-05`/FR-008/FR-009 e o comportamento atual de logar/descartar erro por mensagem nos workers. |
| Não alterar `go.mod`/`go.sum` por novas bibliotecas; apenas `go mod tidy` se necessário após conferência | `google/uuid` já é dependência direta; reduz risco e mudanças supérfluas. |
| Schema apenas por `scripts/sql/init.sql`, ConfigMaps e `scripts/sql/ddl_create_database.sql`; nenhuma migration nova; volumes locais recriados com seed UUID | Decisão `D3`/`D9` + `DC1`; não há dados a preservar. |
| Bump `balances-api` `4.0.0` e `ledger-events` `2.0.0`; workers permanecem `v2.1.0`/`v1.1.0` | `D10` + `DC3`; somente os contratos que expõem `account_id` no OpenAPI sobem de major. |
| Atualizar também `authorizer-api/docs/specs/001-autorizacao-de-transacao/{spec,plan,tasks}.md` além do `refinement.md`, sem código | `D6` + `DC2`; elimina referência numérica residual nos documentos gerados. |
| Preservar specs históricas `001`–`005`/equivalentes e registrar a mudança em `006`; atualizar diagramas estruturais afetados com `owner`/`source`/`revisado` | `D12`/`RN-15`/FR-019. |
| Usar `00000000-0000-4000-8000-000000000001` com `org-1` em todo seed/smoke/k6/exemplo local | `D7`; UUID de teste reconhecível e não nulo. |

## Riscos e Mitigações

| Risco | Mitigação |
|---|---|
| Quebra coordenada entre serviços e artefatos locais (API/workers/SNS/`ledger-events`/k6/Postman) | Implementar e verificar por fase na ordem do plano; grep final por `account_id` numérico residual; rodar suíte de todos os quatro repositórios Go; regenerar Postman a partir dos OpenAPIs finais. |
| Esquecimento de pontos de validação (path vs query vs DTO vs MCP vs SQS) gerando códigos de erro divergentes | Centralizar a regra de UUID em helper por serviço; tabela de erros da spec e testes de tabela cobrindo ausente/vazio/malformado/numérico/nulo/maiúsculo em cada borda. |
| `uuid.Parse` aceitar UUID nulo como sintaticamente válido | Helper sempre rejeita `uuid.Nil`; testes explícitos em domínio, handlers, MCP, workers e `ledger-events`. |
| Normalização inconsistente (saída preservando maiúsculas) | Helper retorna `parsed.String()` minúsculo e é aplicado antes de persistir/publicar/responder; testes com entrada maiúscula. |
| Mocks de porta desatualizados após `AccountID` mudar de `int64` para `string` | Regenerar/conferir `ports/mock.go` nos repos afetados; `go test ./...` acusa assinaturas divergentes. |
| Testes existentes com `account_id` numérico ou fixtures antigas | Fase 1–4 inclui tarefa explícita de atualizar todos os testes listados; grep por `AccountID`/`account_id` e valores numéricos antes do fechamento. |
| `VARCHAR(36)` em PK/índices ou queries com `?`/scan de tipo errado | Atualizar schema, queries, struct scan e `sqlmock` tests; preservar `date, account_id, org_id` e índices; verificar `go test`/`go vet`. |
| Quebra de `make arch-check` por helper/core importando lib proibida | `google/uuid` é permitido e o helper fica no domínio; rodar `make arch-check` no checkpoint e no fechamento. |
| Resíduos em documentação/diagramas/specs do `authorizer-api` ou alteração indevida de specs históricas | Tarefas dedicadas de contrato/docs/diagramas; revisar `git diff`/`git status` e confirmar que `001`–`005` não foram tocadas. |
| `make test` abrir navegador ou depender de serviços externos | Usar `go test ./...`, `go build ./...`, `go vet ./...`, `gofmt -l .`, `make arch-check`; testes herméticos. |

## Fases de Execução

1. **Fase 0 — Baseline**: rodar verificações iniciais nos quatro repos Go, ler contratos/docs vigentes e confirmar pontos de atualização; nenhuma edição de código.
2. **Fase 1 — `balances-api` núcleo e bordas**: criar helper de UUID no domínio, migrar domínio/portas/aplicação/DTOs/handlers/MySQL/SNS/MCP/testes para `string` UUID mantendo regras de erro atuais; checkpoint com suíte e `arch-check` verdes.
3. **Fase 2 — `balances-worker`**: consumir/normalizar UUID, projetar `daily_balances` com `VARCHAR(36)`/string, atualizar queries, payloads de exemplo e testes; checkpoint.
4. **Fase 3 — `ledger-worker`**: consumir `process_entry` com UUID, validar/rejeitar mensagens inválidas, enviar `account_id` string ao `ledger-events`, atualizar testes e exemplos; checkpoint.
5. **Fase 4 — `ledger-events`**: migrar domínio, filtro opcional, requests/responses, MySQL, SNS e testes para UUID string com `400 {"message":"account_id must be a valid UUID"}`; checkpoint.
6. **Fase 5 — Infraestrutura local, seeds e scripts**: atualizar `init.sql`, `ddl_create_database.sql`, ConfigMaps, seed UUID, smoke MCP, eventos locais, `ledger-events` schema/configmap, k6 e Kong README; checkpoint.
7. **Fase 6 — Contratos, documentação e Postman**: atualizar `api/openapi.yaml` (`4.0.0` e `2.0.0`), READMEs, `docs/mcp.md`, `docs/platform.md`, diagramas afetados, docs do `authorizer-api` e regenerar Postman; checkpoint.
8. **Fase 7 — Fechamento**: formatação, suíte/build/vet/arch-check nos quatro repos, grep de resíduos, revisão de SCs e confirmação de que specs históricas e comportamentos fora do escopo permanecem intactos.

## Verificação

```bash
# executar na raiz de cada repo Go afetado: balances-api, balances-worker, ledger-worker, ledger-events
gofmt -l .
go test ./...
go build ./...
go vet ./...
make arch-check
```

Verificações adicionais:

- `git status --porcelain` em `balances-api`, `balances-worker`, `ledger-worker`, `ledger-events`, `infra-local` e `authorizer-api` para confirmar apenas arquivos esperados.
- `grep -rnE 'account_id.*(bigint|int64|integer)|AccountID.*int64|"account_id":[[:space:]]*[0-9]'` nos arquivos vigentes dos serviços, scripts e docs (excluindo specs históricas e `docs/plan/006...`), confirmando ausência de resíduos numéricos.
- `cd infra-local/scripts/postman && python3 generate.py` e inspecionar as coleções geradas para `balances-api` (`4.0.0`) e `ledger-events` (`2.0.0`) com `account_id` string UUID.
- Com Docker/LocalStack disponível, recriar volumes (`make down`/`make up` nos serviços locais) e executar o smoke MCP (`make mcp-smoke` no `balances-api`) com o seed `00000000-0000-4000-8000-000000000001`.
