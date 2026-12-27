# Tarefas: `balances-api` — Migração do `account_id` de numérico para UUID em todo o ecossistema

**Repo**: `github.com/clodoaldomarques/balances-api` (com tarefas coordenadas em `balances-worker`, `ledger-worker`, `ledger-events`, `infra-local` e documentos do `authorizer-api`)

**Branch**: `006-account-id-uuid-breaking`

**Entrada**: [spec.md](spec.md) e [plan.md](plan.md) deste diretório; `docs/specs/constitution.md`, `docs/platform.md` e código atual.

**Convenção**: `[ ]` = a fazer; `[x]` = concluído **no código e verificado**. Cada checkpoint exige `go test ./...`, `go build ./...` e `go vet ./...` verdes (e `make arch-check` quando existir).

## Fase 0: Baseline

- [x] T001 Rodar baseline nos quatro repositórios Go afetados (`gofmt -l .`, `go test ./...`, `go build ./...`, `go vet ./...`, `make arch-check` em `balances-api`, `balances-worker`, `ledger-worker` e `ledger-events`) e registrar o estado inicial antes de qualquer alteração
- [x] T002 [P] Conferir os pontos de atualização de contrato/documentação: `api/openapi.yaml` de `balances-api` e `ledger-events`, `README.md` dos quatro serviços Go, `docs/mcp.md`, `docs/platform.md`, `docs/model/` de `balances-api` e `ledger-events`, `infra-local/minikube/{k6/configmap.yaml,kong/README.md}`, `infra-local/scripts/postman/` e `authorizer-api/docs/{plan,specs}/001-autorizacao-de-transacao/`
- [x] T003 [P] Confirmar que as specs históricas `001`–`005` do `balances-api` (e equivalentes dos demais repos) permanecem intocadas e revisar `docs/specs/README.md`/status da spec `006`

**Checkpoint**: suíte verde no estado inicial e pontos de atualização mapeados.

---

## Fase 1: `balances-api` — domínio, portas, aplicação e bordas

- [x] T004 [US1][US2][US4] Criar `internal/core/accounts/domain/account_id.go` com helper de parsing/normalização de UUID canônico (`github.com/google/uuid`, aceita maiúsculas/minúsculas, rejeita `uuid.Nil`, retorna minúsculo) e `internal/core/accounts/domain/account_id_test.go` cobrindo válido/maiúsculo/nulo/numérico/malformado/ausente
- [x] T005 [US1] Atualizar `internal/core/accounts/domain/account.go`, `entry.go` e `events.go` para `AccountID string` (conta, entrada e eventos `create_account`/`update_account`/`process_entry`)
- [x] T006 [US2] Atualizar `internal/core/daily/domain/balance.go` para `AccountID string`
- [x] T007 [US1][US2] Atualizar as assinaturas de `internal/core/accounts/ports/{inbound.go,outbound.go}` e `internal/core/daily/ports/{inbound.go,outbound.go}` para `accountID string` e regenerar/conferir `internal/core/accounts/ports/mock.go` com `go generate ./internal/core/accounts/ports/...`
- [x] T008 [US1][US2] Atualizar `internal/core/accounts/application/service.go` e `internal/core/daily/application/service.go` para receber/repassar `AccountID string`, mantendo as demais regras de negócio inalteradas
- [x] T009 [US1] Atualizar `internal/adapters/inbound/http/accounts/types.go`: DTOs com `AccountID string`, `account_id` obrigatório em `PostAccountRequest` e validação canônica/não nula retornando `ERR0002` para ausente/vazio/malformado/numérico/nulo
- [x] T010 [US1] Atualizar `internal/adapters/inbound/http/accounts/handler.go`: parse do path `accountID` como UUID (`ERR0001` quando malformado/numérico/nulo) em `UpdateAccountLimits`/`UpdateAccountStatus` e respostas com `account_id` string minúsculo
- [x] T011 [US2] Atualizar `internal/adapters/inbound/http/daily/{types.go,handler.go}`: `account_id` obrigatório na query (ausente/vazio → `ERR0002`; malformado/numérico/nulo → `ERR0001`) e resposta com `account_id` string UUID
- [x] T012 [US1][US2] Atualizar `internal/adapters/outbound/mysql/{service.go,tables.go,daily.go}` para persistir/consultar/ler `account_id` como string UUID (`VARCHAR(36)`), mantendo queries, transações e índices existentes
- [x] T013 [US3] Atualizar `internal/adapters/outbound/sns/service.go` e o fluxo de publicação para emitir `event_data.account_id` como string UUID canônica minúscula em `create_account`, `update_account` e `process_entry`
- [x] T014 [US4] Atualizar `internal/adapters/inbound/mcp/server.go`: `get_account` recebe/retorna `account_id` string UUID, rejeita inválido/nulo/numérico/ausente com erro de ferramenta (`isError: true`) sem chamar o caso de uso
- [x] T015 [P][US1][US2][US4] Atualizar fixtures e testes de domínio/aplicação/contrato: `internal/core/accounts/domain/account_test.go`, `internal/core/accounts/application/{service_test.go,ports_contract_test.go}`, `internal/core/daily/domain/balance_test.go`, `internal/core/daily/application/retrieve_balance_test.go`
- [x] T016 [P][US1][US2] Atualizar testes HTTP: `internal/adapters/inbound/http/accounts/handler_test.go`, `internal/adapters/inbound/http/daily/handler_test.go` e `internal/adapters/inbound/http/server/{daily_test.go,mcp_test.go}` para UUID e códigos `ERR0001`/`ERR0002`/`ERR0003`
- [x] T017 [P][US2][US4] Atualizar `internal/adapters/outbound/mysql/daily_test.go` e `internal/adapters/inbound/mcp/server_test.go` para UUID string, incluindo rejeição de nulo/numérico/malformado e normalização de maiúsculas

**Checkpoint**: `gofmt -l .`, `go test ./...`, `go build ./...`, `go vet ./...` e `make arch-check` verdes em `balances-api`; nenhum `AccountID int64` residual no código/testes do repo.

---

## Fase 2: `balances-worker`

- [x] T018 [US3] Criar helper de validação/normalização de UUID em `internal/core/daily/domain/` e atualizar `internal/core/daily/domain/{balance.go,events.go}` para `AccountID string`
- [x] T019 [US3] Atualizar `internal/core/daily/application/service.go` para validar/normalizar `account_id` UUID e rejeitar mensagens inválidas/nulas/numéricas/ausentes sem projeção; conferir/regenerar `internal/core/daily/ports/mock.go` com `go generate ./internal/core/daily/ports/...`
- [x] T020 [US3] Atualizar `internal/adapters/inbound/sqs/{types.go,service.go,consumer.go}` para decodificar `account_id` como string UUID, rejeitar tipo numérico/valor inválido e manter o tratamento atual de mensagem inválida
- [x] T021 [US3] Atualizar `internal/adapters/outbound/mysql/{service.go,tables.go}` para persistir/ler `account_id` string UUID em `VARCHAR(36)` e projetar `daily_balances` com o UUID
- [x] T022 [P][US3] Atualizar testes e fixtures: `internal/core/daily/domain/balance_test.go`, `internal/core/daily/application/{service_test.go,ports_contract_test.go}`, `internal/adapters/inbound/sqs/service_test.go` e `internal/adapters/inbound/http/server/server_test.go`

**Checkpoint**: `gofmt -l .`, `go test ./...`, `go build ./...`, `go vet ./...` e `make arch-check` verdes em `balances-worker`.

---

## Fase 3: `ledger-worker`

- [x] T023 [US3] Criar helper de validação/normalização de UUID em `internal/core/ledger/domain/` e atualizar `internal/core/ledger/domain/event.go` para `AccountID string`
- [x] T024 [US3] Atualizar `internal/core/ledger/application/service.go` para validar/normalizar `account_id` UUID e rejeitar mensagem inválida/nula/numérica/ausente sem chamar o `ledger-events`; conferir/regenerar `internal/core/ledger/ports/mock.go` com `go generate ./internal/core/ledger/ports/...`
- [x] T025 [US3] Atualizar `internal/adapters/inbound/sqs/{types.go,consumer.go}` para `account_id` string UUID, rejeitando payload numérico/inválido/nulo/ausente conforme tratamento atual de mensagem inválida
- [x] T026 [US3] Atualizar `internal/adapters/outbound/ledger-api/{types.go,ledger_events.go}` para enviar `account_id` string UUID canônica no `POST /v1/ledger/events`
- [x] T027 [P][US3] Atualizar testes e fixtures: `internal/core/ledger/application/{service_test.go,port_contract_test.go}`, `internal/adapters/inbound/sqs/consumer_test.go` e `internal/adapters/outbound/ledger-api/ledger_events_test.go`

**Checkpoint**: `gofmt -l .`, `go test ./...`, `go build ./...`, `go vet ./...` e `make arch-check` verdes em `ledger-worker`.

---

## Fase 4: `ledger-events`

- [x] T028 [US3] Criar helper de validação/normalização de UUID em `internal/core/ledger/domain/` e atualizar `internal/core/ledger/domain/{event.go,filter.go}` para `AccountID string` / `AccountID *string`, rejeitando UUID nulo com `ErrValidation{Msg: "account_id must be a valid UUID"}`
- [x] T029 [US3] Atualizar `internal/adapters/inbound/http/ledger/request.go`: `EventRequest.AccountID string`, validação obrigatória de UUID (ausente/vazio/inválido/nulo/numérico → `400 {"message":"account_id must be a valid UUID"}`) e conversão para entidade
- [x] T030 [US3] Atualizar `internal/adapters/inbound/http/ledger/list_request.go`: filtro `account_id` opcional como UUID string; quando presente e inválido/nulo/numérico retornar `400 {"message":"account_id must be a valid UUID"}`; quando omitido não filtrar
- [x] T031 [US3] Atualizar `internal/adapters/inbound/http/ledger/response.go` para responder `account_id` string UUID minúsculo
- [x] T032 [US3] Atualizar `internal/adapters/outbound/mysql/{type.go,repository.go}` para persistir/consultar `event.account_id` como string UUID (`VARCHAR(36)`), mantendo filtros, paginação, ordenação e limite de 3 meses
- [x] T033 [US3] Atualizar `internal/adapters/outbound/sns/{types.go,service.go}` para publicar `account_id` string UUID canônica no evento SNS
- [x] T034 [US3] Atualizar `internal/core/ledger/application/services.go` e portas/mocks (`internal/core/ledger/ports/mock.go` via `go generate ./internal/core/ledger/ports/...`) para o tipo string UUID, sem alterar regras de negócio
- [x] T035 [P][US3] Atualizar testes: `internal/core/ledger/domain/filter_test.go`, `internal/core/ledger/application/services_test.go`, `internal/adapters/inbound/http/ledger/handler_test.go`, `internal/adapters/outbound/mysql/repository_test.go` e `internal/adapters/outbound/sns/types_test.go`, cobrindo mensagem `account_id must be a valid UUID` para ausente/inválido/nulo/numérico e normalização de maiúsculas

**Checkpoint**: `gofmt -l .`, `go test ./...`, `go build ./...`, `go vet ./...` e `make arch-check` verdes em `ledger-events`.

---

## Fase 5: Infraestrutura local, seeds e scripts

- [x] T036 [US5] Atualizar `scripts/sql/init.sql` do `balances-api` para `account_id varchar(36)` em `accounts`, `entries` e `daily_balances` e seed da conta `00000000-0000-4000-8000-000000000001` com `org_id` `org-1`
- [x] T037 [P][US5] Atualizar o DDL de referência `scripts/sql/ddl_create_database.sql` do `balances-api` para `account_id varchar(36)`, sem criar migrations (DC1)
- [x] T038 [P][US5] Atualizar `scripts/k8s/app-configmap.yaml` do `balances-api` para `account_id varchar(36)` no schema SQL embutido
- [x] T039 [US4][US5] Atualizar `scripts/mcp-smoke-test.sh` do `balances-api`: `ACCOUNT_ID` padrão `00000000-0000-4000-8000-000000000001` enviado/comparado como string JSON
- [x] T040 [P][US5] Atualizar `scripts/sql/init.sql` do `balances-worker` para `account_id varchar(36)` em `accounts`, `entries` e `daily_balances` e seed UUID com `org_id` `org-1`
- [x] T041 [P][US5] Atualizar `scripts/docker/localstack/event.json` do `balances-worker` para `account_id` string UUID
- [x] T042 [P][US5] Atualizar `scripts/docker/localstack/event.json` do `ledger-worker` para `account_id` string UUID
- [x] T043 [P][US5] Atualizar `scripts/sql/init.sql` e `scripts/k8s/configmap.yaml` do `ledger-events` para `event.account_id varchar(36)`
- [x] T044 [P][US5] Atualizar `infra-local/minikube/k6/configmap.yaml`: `TEST_ACCOUNT_ID: "00000000-0000-4000-8000-000000000001"` em string e remover `Number(...)` do payload de `account_id`
- [x] T045 [P][US5] Atualizar `infra-local/minikube/kong/README.md` substituindo exemplos numéricos por UUID string em contas, entries, daily e ledger events

**Checkpoint**: schemas, seeds, ConfigMaps, smoke, eventos de exemplo, k6 e exemplos do Kong alinhados ao UUID; nenhuma migration nova e nenhuma referência numérica residual nesses arquivos.

---

## Fase 6: Contratos, documentação, diagramas e Postman

- [x] T046 [US1][US5] Atualizar `api/openapi.yaml` do `balances-api` para `info.version: 4.0.0`, todo `account_id` como `type: string`/`format: uuid`, `AccountRequest.account_id` obrigatório, sem promessa de geração pelo servidor, exemplos UUID canônicos e remoção de exemplos numéricos
- [x] T047 [P][US3][US5] Atualizar `api/openapi.yaml` do `ledger-events` para `info.version: 2.0.0`, `account_id` string UUID nas entradas/filtro/respostas, exemplos UUID e exemplos de `400` para `account_id` inválido
- [x] T048 [P][US1][US5] Atualizar `README.md` do `balances-api`: release atual `v4.0.0`, exemplos de `account_id` UUID, documentação do seed local e do contrato OpenAPI `4.0.0`
- [x] T049 [P][US4] Atualizar `docs/mcp.md` do `balances-api`: `account_id` como string UUID, exemplos `00000000-0000-4000-8000-000000000001` e manutenção do caráter somente-leitura/stateless/sem autenticação própria
- [x] T050 [P][US5] Atualizar `docs/platform.md` do `balances-api` registrando o contrato/schema com `account_id` UUID (`VARCHAR(36)`) e mantendo a composição/guarda arquitetural inalteradas
- [x] T051 [P][US5] Atualizar `docs/model/03 - C4 - Domain.puml` do `balances-api` para `AccountID : string` e metadados `owner`, `source` e `revisado`
- [x] T052 [P][US5] Atualizar `README.md` do `ledger-events`: release atual `v2.0.0`, exemplos de `account_id` UUID no POST/GET e tabela de filtros
- [x] T053 [P][US5] Atualizar `docs/model/03 - C4 - Domain.mmd`, `docs/model/05 - DER.mmd` e `docs/model/README.md` do `ledger-events` para `AccountID` string/`account_id varchar(36)` e metadados `owner`/`source`/`revisado`
- [x] T054 [P][US5] Revisar/atualizar `README.md` e docs vigentes do `balances-worker` para o contrato UUID, mantendo a versão atual `v2.1.0`
- [x] T055 [P][US5] Revisar/atualizar `README.md` e docs vigentes do `ledger-worker` para o contrato UUID, mantendo a versão atual `v1.1.0`
- [x] T056 [US6] Atualizar `authorizer-api/docs/plan/001-autorizacao-de-transacao/refinement.md` (DC4/DC8 e referências): `card-api` `POST /v1/cards/lookup` retorna `{"account_id":"00000000-0000-4000-8000-000000000001"}`, `balances-api` recebe `account_id` UUID string, sem exemplos numéricos
- [x] T057 [US6] Atualizar `authorizer-api/docs/specs/001-autorizacao-de-transacao/{spec.md,plan.md,tasks.md}` para `account_id` UUID string no `card-api` e no repasse ao `balances-api`, sem exemplos numéricos e sem implementar código do `card-api`
- [x] T058 [US5] Regenerar as coleções em `infra-local/scripts/postman/` com `python3 generate.py` a partir dos OpenAPIs atualizados e verificar que os exemplos de `account_id` de `balances-api` (`4.0.0`) e `ledger-events` (`2.0.0`) são strings UUID
- [x] T059 [US5] Revisar `docs/specs/README.md` e atualizar o status da spec `006`/índice conforme o fluxo de implementação, mantendo o link para `docs/plan/006-account-id-uuid-breaking/refinement.md`

**Checkpoint**: OpenAPI, READMEs, docs, diagramas e Postman refletem o código e os contratos `4.0.0`/`2.0.0`; docs do `authorizer-api` sem `account_id` numérico residual.

---

## Fase 7: Fechamento

- [x] T060 Rodar `go mod tidy` nos quatro repos Go apenas se necessário e confirmar que nenhuma dependência nova foi adicionada/removida sem justificativa
- [x] T061 Rodar `gofmt -l .`, `go test ./...`, `go build ./...`, `go vet ./...` e `make arch-check` em `balances-api`, `balances-worker`, `ledger-worker` e `ledger-events`
- [x] T062 Revisar resíduos e escopo: grep por `account_id` numérico/`AccountID int64` nos arquivos vigentes dos serviços, scripts e docs (excluindo specs históricas e `docs/plan/006...`); confirmar ausência de novas migrations, de código do `card-api` e de alterações nas specs `001`–`005`
- [x] T063 Revisar `SC-001`..`SC-008` da spec e confirmar que comportamentos fora do escopo (saldo, limites, status, idempotência, período/série diária, filtros, paginação, ordenação, isolamento por tenant, health, graceful shutdown) permanecem inalterados

**Checkpoint final**: todos os critérios de sucesso atendidos e verificações verdes nos repositórios afetados.

## Dependências e Ordem de Execução

- A Fase 0 bloqueia todas as demais e não altera arquivos.
- A Fase 1 (`balances-api`) define o contrato central; as Fases 2, 3 e 4 dependem do tipo `AccountID string` e do helper de UUID como referência, mas podem ser executadas em paralelo entre repositórios após a Fase 1 (ou na ordem 2→3→4).
- A Fase 5 depende das decisões de schema e dos nomes de campo já fixados na spec/plan e pode ser executada em paralelo às Fases 2–4; T039 depende de T014 e do seed T036.
- A Fase 6 depende do código das Fases 1–4 (para refletir o estado real) e de T036–T045 para exemplos/seed; T046 e T047 bloqueiam T058 (Postman).
- A Fase 7 depende de todas as fases anteriores; T061 é o gate final.

## Rastreabilidade

| Requisito | Tarefas |
|---|---|
| FR-001 | T004, T005, T006, T014, T015, T016, T017, T018, T023, T028, T029, T030, T035 |
| FR-002 | T004, T009, T010, T011, T014, T020, T025, T029, T030, T062 |
| FR-003 | T005, T007, T008, T009, T012, T013, T015, T016 |
| FR-004 | T010, T016 |
| FR-005 | T005, T008, T009, T010, T012, T013, T015, T016 |
| FR-006 | T006, T011, T012, T017 |
| FR-007 | T005, T006, T007, T008, T012, T013, T015, T016 |
| FR-008 | T018, T019, T020, T021, T022 |
| FR-009 | T023, T024, T025, T026, T027 |
| FR-010 | T028, T029, T031, T032, T033, T034, T035 |
| FR-011 | T028, T030, T031, T032, T033, T034, T035 |
| FR-012 | T014, T017, T039, T049 |
| FR-013 | T036, T037, T038, T040, T041, T042, T043, T062 |
| FR-014 | T044, T045, T058 |
| FR-015 | T046, T047, T048, T049, T052, T054, T055, T058 |
| FR-016 | T056, T057 |
| FR-017 | T009, T010, T011, T014, T016, T029, T030, T035, T062 |
| FR-018 | T015, T016, T017, T022, T027, T035, T063 |
| FR-019 | T003, T051, T053, T054, T055, T059, T062, T063 |
| SC-001 | T004, T005, T009, T010, T012, T013, T015, T016, T046 |
| SC-002 | T006, T011, T012, T017 |
| SC-003 | T013, T018, T019, T020, T021, T022, T023, T024, T025, T026, T027, T028, T029, T030, T031, T032, T033, T034, T035 |
| SC-004 | T014, T017, T039, T049 |
| SC-005 | T036, T037, T038, T039, T040, T041, T042, T043, T044, T045, T048, T050, T051, T052, T053, T054, T055, T058, T059, T062 |
| SC-006 | T056, T057, T062 |
| SC-007 | T061 |
| SC-008 | T003, T051, T053, T059, T062, T063 |
