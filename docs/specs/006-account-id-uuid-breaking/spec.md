# Especificação da Funcionalidade: Migração do `account_id` de numérico para UUID em todo o ecossistema — `balances-api`

**Branch da funcionalidade**: `006-account-id-uuid-breaking`

**Criado**: 2026-12-27

**Repo**: `github.com/clodoaldomarques/balances-api`

**Status**: Especificada — pronta para implementação

**Entrada**: `docs/plan/006-account-id-uuid-breaking/refinement.md`; `docs/specs/constitution.md`; `docs/platform.md`; `docs/specs/001-regras-de-dominio/spec.md`; `docs/specs/002-api-rest-de-contas/spec.md`; `docs/specs/003-configuracao-e-infraestrutura/spec.md`; `docs/specs/004-observabilidade-e-shutdown/spec.md`; `docs/specs/005-hexagonal-adapters/spec.md`; `api/openapi.yaml`; `docs/mcp.md`; `scripts/sql/init.sql`; `scripts/k8s/app-configmap.yaml`; `scripts/mcp-smoke-test.sh`; documentos atuais dos repositórios irmãos `balances-worker`, `ledger-worker`, `ledger-events`, `infra-local` e `authorizer-api`.

> **Escopo**: esta spec cobre a substituição breaking de `account_id` numérico (`int64`/`bigint`) por UUID canônico em `balances-api`, `balances-worker`, `ledger-worker`, `ledger-events`, `infra-local` (seeds, scripts, k6, Kong e Postman), nos documentos/contratos vigentes e nas docs do `authorizer-api`/`card-api`. Não cobre implementação do `card-api` externo nem migração de dados numéricos existentes. O plano está em [`plan.md`](plan.md) e as tarefas em [`tasks.md`](tasks.md).

## Contexto e Escopo

### Finalidade

O `balances-api` e seus dependentes usam hoje `account_id` como inteiro (`int64` no código Go, `bigint` no MySQL e `integer/int64` no OpenAPI). O objetivo é tornar `account_id` um UUID canônico em todo o ecossistema que o recebe, persiste, publica ou consulta, eliminando identificadores sequenciais previsíveis e unificando a identidade das contas entre API, eventos, workers, `ledger-events`, MCP e ambiente local.

A mudança é **breaking total**: não há janela de compatibilidade, parsing dual ou fallback numérico; dados locais antigos não são migrados e os volumes são recriados com o novo schema e seed em UUID.

### Fronteiras do sistema

```mermaid
flowchart LR
    Cliente[Cliente HTTP / Kong] -->|account_id UUID| API[balances-api]
    MCP[Cliente MCP / agente] -->|get_account UUID string| API
    API -->|accounts, entries, daily_balances VARCHAR 36| MySQL[(MySQL balances)]
    API -->|create_account / update_account / process_entry\naccount_id UUID string| SNS[balances-sns-topic]
    SNS --> BW[balances-worker]
    SNS --> LW[ledger-worker]
    BW -->|daily_balances account_id VARCHAR 36| MySQL
    API -->|GET /v1/balances/daily account_id UUID| MySQL
    LW -->|POST /v1/ledger/events\naccount_id UUID string| LE[ledger-events]
    LE -->|event account_id VARCHAR 36| MySQLLedger[(MySQL ledger)]
    LE -->|events-sns-topic account_id UUID string| SNS2[events-sns-topic]
    Infra[infra-local: seeds, k6, Kong, Postman] -.-> API
    Infra -.-> LE
    Card[card-api externo] -.->|lookup retorna account_id UUID| Auth[authorizer-api: docs/plano]
    Auth -->|entries com account_id UUID| API
```

### Responsabilidades

- **`balances-api`**: validar/normalizar `account_id` UUID em HTTP, MCP, paths e query; persistir `accounts`, `entries` e `daily_balances` em `VARCHAR(36)`; publicar eventos SNS com `account_id` string UUID; expor OpenAPI `4.0.0`.
- **`balances-worker`**: consumir eventos com UUID, validar/normalizar `account_id` e projetar `daily_balances.account_id VARCHAR(36)`.
- **`ledger-worker`**: consumir `process_entry` com UUID, validar/normalizar e repassar `account_id` string UUID ao `ledger-events`.
- **`ledger-events`**: aceitar, persistir, publicar e filtrar `account_id` UUID em `POST`/`GET /v1/ledger/events`; rejeitar entradas inválidas com `400 {"message":"account_id must be a valid UUID"}`.
- **`infra-local`**: manter seeds, k6, exemplos do Kong e Postman com o UUID fixo local.
- **Documentação/contratos**: atualizar README, `docs/platform.md`, `docs/mcp.md`, OpenAPIs, diagramas vigentes e o plano/specs do `authorizer-api`; registrar o contrato externo do `card-api`.

### Fora do escopo

- Implementar ou alterar código do `card-api` (não está no workspace).
- Implementar código novo no `authorizer-api`; apenas os documentos existentes são atualizados.
- Migrar linhas numéricas existentes em MySQL ou preservar volumes locais antigos.
- Janela de compatibilidade/retrocompatibilidade com `account_id` numérico ou parsing dual.
- Alterar `org_id`, `program_id`, `correlation_id`, `event_id`, `x-tenant`, `x-cid`, regras de saldo/limite/status, idempotência, período/série diária, filtros, paginação, ordenação e isolamento por tenant.
- Alterar `auth-api`, `ledger-config` ou `core-sdk`.
- Adicionar autenticação ao MCP ou mudar seu caráter somente-leitura/piloto.
- Reescrever as specs históricas `001`–`005` do `balances-api` ou specs históricas equivalentes dos demais serviços.
- Criar novos arquivos de migration de dados.

### Atores e sistemas participantes

| Nome | Tipo | Papel |
|---|---|---|
| Cliente HTTP / gateway Kong | Ator/Gateway | Envia `x-tenant`/JWT e `account_id` UUID nos endpoints de contas, lançamentos e saldo diário |
| Cliente MCP / agente de IA | Ator | Chama `get_account` com `account_id` UUID em string |
| Desenvolvedor local | Ator | Executa `make up`, seeds, smoke MCP, k6 e Postman com o UUID fixo documentado |
| `balances-api` | Serviço | Valida, persiste, publica eventos e consulta contas/saldos com `account_id` UUID |
| `balances-worker` | Serviço | Consome eventos do `balances-api` e projeta `daily_balances` com UUID |
| `ledger-worker` | Serviço | Consome `process_entry` do SNS e envia `account_id` UUID ao `ledger-events` |
| `ledger-events` | Serviço | Persiste eventos contábeis com `account_id` UUID, consulta por filtro UUID e publica evento SNS com UUID |
| MySQL (`balances` e `ledger`) | Banco | Armazena `accounts`, `entries`, `daily_balances` e `event` com `account_id VARCHAR(36)` |
| SNS / SQS | Fila/mensageria | Transporta eventos com `event_data.account_id` em string UUID |
| `infra-local` | Infraestrutura | Seeds, k6, Kong docs e Postman alinhados ao UUID |
| `card-api` | Sistema externo | Dependência fora do workspace; deve retornar `account_id` UUID no lookup do cartão |
| `authorizer-api` | Documentação | Plano e specs existentes atualizados para consumir e repassar `account_id` UUID |

### Glossário

| Termo | Significado neste projeto |
|---|---|
| UUID canônico | Formato `8-4-4-4-12` (`xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx`) aceito em maiúsculas/minúsculas na entrada e normalizado para minúsculas na saída/armazenamento |
| UUID nulo | `00000000-0000-0000-0000-000000000000`, sempre rejeitado |
| UUID fixo local | `00000000-0000-4000-8000-000000000001`, usado em seeds, smoke, k6, Kong e exemplos com `org_id` `org-1` |
| Breaking change | Mudança sem compatibilidade com o formato numérico anterior |
| Read model | Tabela `daily_balances`, projetada pelo `balances-worker` e lida pelo `balances-api` |
| Tenant | Organização derivada exclusivamente do header `x-tenant` injetado pelo Kong |

## Cenários de Usuário e Testes *(obrigatório)*

### US1 — Contas e lançamentos HTTP com `account_id` UUID (Prioridade: P1)

Como cliente da Balances API, quero enviar e receber `account_id` como UUID em contas e lançamentos, para eliminar identificadores numéricos previsíveis dos contratos de escrita e leitura de contas.

**Por que esta prioridade**: é o contrato central do `balances-api` e base para eventos, projeção e integrações.

**Teste independente**: chamar os handlers HTTP com `httptest`/fake da porta e validar status, envelope de erro, corpo e argumentos repassados ao caso de uso.

**Cenários de aceitação**:

1. **Dado** um corpo válido com `account_id: "00000000-0000-4000-8000-000000000001"`, **Quando** `POST /v1/balances/accounts` é chamado, **Então** responde `201` com o mesmo `account_id` em minúsculas e persiste/publica o evento com string UUID.
2. **Dado** um `account_id` UUID em maiúsculas, **Quando** a conta é criada, **Então** é persistido e devolvido em minúsculas.
3. **Dado** um `POST /v1/balances/accounts` sem `account_id`, com `account_id` malformado, com o UUID nulo ou com um número, **Quando** a requisição chega, **Então** responde `400` com `ERR0002` e não persiste nem publica evento.
4. **Dado** um `account_id` válido no path, **Quando** `PUT /v1/balances/accounts/{accountID}/limits` ou `/status` é chamado, **Então** o fluxo de atualização funciona como antes; **Dado** um path malformado/nulo/numérico, **Então** responde `400` com `ERR0001` sem chamar o caso de uso.
5. **Dado** um `account_id` UUID válido, **Quando** `POST /v1/balances/accounts/entries` é chamado, **Então** responde `200` com `account_id` string UUID; **Dado** `account_id` ausente, malformado, nulo ou numérico, **Então** responde `400` com `ERR0002` e não persiste nem publica evento.
6. **Dado** o `api/openapi.yaml` atualizado, **Quando** inspecionado, **Então** `info.version` é `4.0.0` e todo `account_id` de entrada/saída é `type: string`, `format: uuid`, sem exemplos numéricos, com `account_id` obrigatório em `AccountRequest` e sem a promessa de geração pelo servidor.

---

### US2 — Consulta de saldo diário com `account_id` UUID (Prioridade: P1)

Como cliente autenticado, quero consultar `GET /v1/balances/daily` usando `account_id` UUID, para ler o read model de saldos diários com o novo identificador.

**Por que esta prioridade**: é a leitura de negócio principal que depende do read model projetado pelo `balances-worker`.

**Teste independente**: chamar `GET /v1/balances/daily` com fake de `RetrieveBalanceByPeriodUseCase` e validar query, status, corpo e isolamento por tenant.

**Cenários de aceitação**:

1. **Dado** `account_id=00000000-0000-4000-8000-000000000001`, `from` e `to` válidos e `x-tenant`, **Quando** a requisição chega, **Então** responde `200` com `data[].account_id` em string UUID canônica, mantendo ordem crescente, série contínua e regras de período atuais.
2. **Dado** `account_id` ausente ou vazio, **Quando** a requisição chega, **Então** responde `400` com `ERR0002` e não chama o caso de uso.
3. **Dado** `account_id` malformado, numérico ou o UUID nulo, **Quando** a requisição chega, **Então** responde `400` com `ERR0001` e não chama o caso de uso.
4. **Dado** um UUID de outro tenant, **Quando** a consulta usa o `x-tenant` do chamador, **Então** o isolamento atual por tenant é mantido e nenhum dado de outro tenant é retornado.

---

### US3 — Eventos SNS/SQS e consumidores com `account_id` UUID (Prioridade: P1)

Como mantenedor do fluxo assíncrono, quero que eventos e consumidores usem `account_id` UUID, para que projeção diária e registro contábil continuem coerentes entre os serviços.

**Por que esta prioridade**: eventos são a fronteira entre `balances-api`, workers e `ledger-events`; um desalinhamento quebra o fluxo ponta a ponta.

**Teste independente**: testes unitários de domínio/adapters e integração local via Docker Compose/LocalStack com uma conta semeada em UUID.

**Cenários de aceitação**:

1. **Dado** uma conta criada ou lançamento aplicado no `balances-api`, **Quando** o evento SNS é publicado, **Então** `event_data.account_id` é uma string UUID canônica em `create_account`, `update_account` e `process_entry`.
2. **Dado** um evento com `account_id` UUID, **Quando** o `balances-worker` o consome, **Então** projeta `daily_balances.account_id` como `VARCHAR(36)` com o mesmo UUID e o `GET /v1/balances/daily` o devolve em string; **Dado** `account_id` inválido/nulo/numérico/ausente, **Então** não há projeção válida e a mensagem é tratada como inválida.
3. **Dado** um `process_entry` com `account_id` UUID, **Quando** o `ledger-worker` o consome, **Então** valida o UUID e envia `POST /v1/ledger/events` com `account_id` string; **Dado** um UUID inválido/nulo/numérico/ausente, **Então** a mensagem é tratada como inválida sem fallback numérico nem chamada ao `ledger-events`.
4. **Dado** um `account_id` UUID válido, **Quando** `POST /v1/ledger/events` é chamado, **Então** responde `201` com `account_id` UUID string, persiste em `event.account_id VARCHAR(36)` e publica no SNS com `account_id` UUID string; **Dado** ausente, malformado, nulo ou numérico, **Então** responde `400` com `{"message": "account_id must be a valid UUID"}`.
5. **Dado** o filtro opcional `account_id=00000000-0000-4000-8000-000000000001` válido em `GET /v1/ledger/events`, **Quando** a consulta é feita, **Então** filtra pelo UUID e retorna `account_id` em string; **Dado** filtro inválido/nulo/numérico quando presente, **Então** responde `400` com `{"message": "account_id must be a valid UUID"}`, mantendo paginação, ordenação, período máximo de 3 meses e isolamento por `x-tenant`; **Dado** filtro omitido, **Então** não é aplicado.
6. **Dado** um evento persistido no `ledger-events`, **Quando** ele é publicado no SNS, **Então** o payload contém `account_id` como string UUID canônica.

---

### US4 — MCP `get_account` com `account_id` UUID (Prioridade: P1)

Como cliente MCP/agente de IA, quero consultar `get_account` com `account_id` em string UUID, para manter a ferramenta somente-leitura alinhada ao novo identificador.

**Por que esta prioridade**: a ferramenta expõe o contrato de leitura do `balances-api` a clientes MCP e quebraria imediatamente com o novo formato.

**Teste independente**: testes do adapter MCP com transporte in-memory e smoke test contra a stack local.

**Cenários de aceitação**:

1. **Dado** `account_id` string UUID válido e `org_id`, **Quando** `tools/call` de `get_account` é executado, **Então** a saída estruturada contém o mesmo `account_id` em string UUID canônica.
2. **Dado** `account_id` malformado, nulo, numérico ou ausente, **Quando** a ferramenta é chamada, **Então** retorna erro de ferramenta (`isError: true`) sem chamar o caso de uso.
3. **Dado** o script `scripts/mcp-smoke-test.sh`, **Quando** executado contra a stack com o seed local, **Então** envia `account_id` como string `00000000-0000-4000-8000-000000000001` e valida o retorno com sucesso.
4. **Dado** o contrato/documentação do MCP atualizado (`docs/mcp.md`), **Quando** consultado, **Então** `account_id` aparece como string UUID e o caráter somente-leitura/stateless/sem autenticação própria permanece documentado.

---

### US5 — Infraestrutura local, seeds, scripts e documentação (Prioridade: P2)

Como desenvolvedor local, quero seeds, scripts, k6, Kong, Postman e documentação usando o UUID fixo, para conseguir testar o ecossistema sem identificadores numéricos residuais.

**Por que esta prioridade**: garante experiência de desenvolvimento e evidências coerentes, sem bloquear o núcleo funcional P1.

**Teste independente**: recriar volumes (`make down`/`make up`) e executar smoke MCP, fluxo k6 e inspeção do Postman/documentação.

**Cenários de aceitação**:

1. **Dado** um ambiente local recriado, **Quando** os volumes são inicializados, **Então** `accounts`, `entries` e `daily_balances` (nos bancos dos serviços) e `event` (no `ledger-events`) são criados com `account_id VARCHAR(36)` e a conta de exemplo existe com `account_id` `00000000-0000-4000-8000-000000000001` e `org_id` `org-1` em `balances-api` e `balances-worker`.
2. **Dado** `scripts/sql/init.sql`, `scripts/sql/ddl_create_database.sql` (DDL de referência, sem migration nova) e os ConfigMaps de schema, **Quando** comparados, **Então** o DDL/seed estão alinhados em `VARCHAR(36)` e não há novos arquivos de migration de dados.
3. **Dado** o k6 configurado, **Quando** os testes enviam eventos, **Então** `TEST_ACCOUNT_ID` é o UUID fixo em string e o payload não usa `Number(...)`.
4. **Dado** os exemplos do Kong (`infra-local/minikube/kong/README.md`), **Quando** executados, **Então** usam `account_id` UUID em string, incluindo `GET /v1/balances/daily`.
5. **Dado** as coleções Postman geradas por `infra-local/scripts/postman/generate.py`, **Quando** regeneradas a partir dos OpenAPIs, **Então** os exemplos de `account_id` em `balances-api` (`4.0.0`) e `ledger-events` (`2.0.0`) são string UUID.
6. **Dado** o README, `docs/platform.md`, `docs/mcp.md`, docs equivalentes dos serviços afetados e diagramas vigentes, **Quando** revisados, **Então** descrevem `account_id` UUID, versão `4.0.0` do contrato do `balances-api`, versão `2.0.0` do contrato do `ledger-events` e o UUID fixo local; as specs históricas `001`–`005` permanecem intactas; `balances-worker` e `ledger-worker` mantêm suas versões atuais (`v2.1.0` e `v1.1.0`).

---

### US6 — Contrato externo `card-api` e plano do `authorizer-api` (Prioridade: P2)

Como mantenedor do ecossistema, quero que o contrato externo do `card-api` e o plano do `authorizer-api` documentem `account_id` UUID, para evitar que um contrato numérico residual quebre a autorização futuramente.

**Por que esta prioridade**: é uma dependência externa/documental que não bloqueia o núcleo do `balances-api`, mas precisa ficar explícita para consistência do ecossistema.

**Teste independente**: revisão do plano e das specs `001-autorizacao-de-transacao` do `authorizer-api` e dos documentos de contrato do `card-api`/`balances-api`.

**Cenários de aceitação**:

1. **Dado** o plano do `authorizer-api` (`docs/plan/001-autorizacao-de-transacao/refinement.md`), **Quando** consultado, **Então** o contrato do `card-api` (`POST /v1/cards/lookup`) descreve `{"account_id": "00000000-0000-4000-8000-000000000001"}` como string UUID canônica, sem exemplo numérico.
2. **Dado** o mesmo plano e as specs geradas em `authorizer-api/docs/specs/001-autorizacao-de-transacao/`, **Quando** consultados, **Então** o contrato do `balances-api` (`POST /v1/balances/accounts/entries`) é descrito com `account_id` repassado como string UUID, coerente com o OpenAPI `4.0.0`, sem exemplos numéricos.
3. **Dado** a documentação do ecossistema, **Quando** consultada, **Então** o `card-api` é registrado como dependência externa que precisa retornar `account_id` UUID e o `authorizer-api` o repassa como string, sem implementação de código do `card-api` neste workspace.

---

### Casos Limite

- `account_id` em maiúsculas é aceito e normalizado para minúsculas na persistência, respostas, eventos e payloads; a saída nunca preserva maiúsculas.
- UUID nulo `00000000-0000-0000-0000-000000000000` é rejeitado em todas as entradas, mesmo tendo formato sintaticamente válido.
- `account_id` numérico (ex.: `123` no JSON, path ou query) é rejeitado sem coerção; não existe parsing dual/fallback.
- Em `POST /v1/balances/accounts` ou `/accounts/entries`, `account_id` ausente, vazio, malformado, numérico ou nulo cai na validação do DTO (`ERR0002`), não em erro genérico de bind (`ERR0001`).
- `GET /v1/balances/daily` sem `account_id`/vazio retorna `ERR0002`; com valor inválido/nulo/numérico retorna `ERR0001`, sem chamar o caso de uso.
- `GET /v1/ledger/events` sem `account_id` não aplica filtro; com `account_id` presente e inválido/nulo/numérico retorna `400 {"message":"account_id must be a valid UUID"}`.
- Mensagem SNS/SQS com `account_id` inválido, numérico ou ausente é tratada como mensagem inválida pelo worker/consumidor, sem projeção/repasse válido e sem fallback numérico.
- UUID válido pertencente a outro tenant não vaza dados: o isolamento existente por `x-tenant` é preservado em `balances-api` e `ledger-events`.
- `POST /v1/balances/accounts` não gera identificador quando `account_id` é omitido; o servidor apenas valida o valor enviado pelo cliente.
- O contrato OpenAPI do `balances-api` não mantém exemplos numéricos residuais nem a descrição de geração do identificador pelo servidor.
- `balances-worker` e `ledger-worker` não têm bump de versão nesta mudança (DC3); `ledger-events` sobe para `2.0.0` e `balances-api` para `4.0.0`.

## Requisitos *(obrigatório)*

### Requisitos Funcionais

- **FR-001**: Todo `account_id` deve ser um UUID canônico `8-4-4-4-12`, aceito de forma case-insensitive na entrada, normalizado para minúsculas na persistência/saída e com o UUID nulo rejeitado. (RN-01, RN-02)
- **FR-002**: Nenhum contrato HTTP, MCP, evento SNS/SQS, payload do `ledger-worker`, schema MySQL, seed ou script pode aceitar, emitir ou documentar `account_id` numérico; não deve existir parsing dual nem fallback numérico. (RN-05, D2, D5)
- **FR-003**: `POST /v1/balances/accounts` deve exigir `account_id` UUID informado pelo cliente, sem geração pelo servidor; deve responder `201` com o UUID normalizado em minúsculas, persistir/publicar o evento com string UUID e rejeitar ausência/vazio/malformado/numérico/nulo com `400 ERR0002` sem persistir nem publicar. (RN-03, D4, D11)
- **FR-004**: `PUT /v1/balances/accounts/{accountID}/limits` e `/status` devem aceitar `accountID` como UUID no path; valor malformado/numérico/nulo deve retornar `400 ERR0001` antes de chamar o caso de uso, mantendo as regras atuais para UUID válido. (US1, D11)
- **FR-005**: `POST /v1/balances/accounts/entries` deve exigir `account_id` UUID no corpo; deve responder `200` com string UUID e rejeitar ausência/vazio/malformado/numérico/nulo com `400 ERR0002` sem persistir nem publicar. (RN-04, D11)
- **FR-006**: `GET /v1/balances/daily` deve exigir `account_id` UUID na query; ausência/vazio retorna `400 ERR0002`; malformado/numérico/nulo retorna `400 ERR0001`; resposta traz `account_id` em string UUID, mantendo série contínua, ordem crescente, período e isolamento por `x-tenant`. (RN-04, D11, RN-12)
- **FR-007**: O domínio, as portas, o caso de uso, o adapter MySQL e o publicador SNS do `balances-api` devem usar `account_id` UUID string; `accounts.account_id`, `entries.account_id` e `daily_balances.account_id` devem ser `VARCHAR(36)`; os eventos `create_account`, `update_account` e `process_entry` devem publicar `event_data.account_id` como string UUID canônica. (RN-08, RN-13, D8)
- **FR-008**: O `balances-worker` deve consumir eventos com `account_id` UUID string, validar/normalizar o valor e projetar `daily_balances.account_id VARCHAR(36)`; evento com `account_id` inválido/nulo/numérico/ausente não pode gerar projeção válida. (US3, RN-05)
- **FR-009**: O `ledger-worker` deve consumir `process_entry` com `account_id` UUID string, validar/normalizar e enviar `POST /v1/ledger/events` com `account_id` UUID string; mensagem inválida/nula/numérica/ausente deve ser tratada como inválida, sem chamar o `ledger-events` e sem fallback numérico. (US3)
- **FR-010**: O `ledger-events` deve exigir `account_id` UUID em `POST /v1/ledger/events`; entrada ausente/malformada/numérica/nula deve retornar `400 {"message":"account_id must be a valid UUID"}`; entrada válida deve responder `201` com UUID minúsculo, persistir `event.account_id VARCHAR(36)` e publicar no SNS com `account_id` UUID string. (RN-04, RN-13, D11)
- **FR-011**: `GET /v1/ledger/events` deve aceitar `account_id` UUID opcional como filtro; quando presente e inválido/nulo/numérico, retornar `400 {"message":"account_id must be a valid UUID"}`; quando válido, filtrar e retornar `account_id` string UUID; quando omitido, não aplicar filtro; manter paginação, ordenação, limite de 3 meses e isolamento por `x-tenant`. (RN-04, D11, RN-12)
- **FR-012**: A ferramenta MCP `get_account` deve usar `account_id` como string UUID na entrada e na saída, retornar erro de ferramenta (`isError: true`) sem chamar o caso de uso para valor inválido/nulo/numérico/ausente e permanecer somente-leitura, stateless e sem autenticação própria; o smoke script deve usar o UUID fixo local como string. (US4, D5)
- **FR-013**: O schema local deve ser entregue atualizando `balances-api/scripts/sql/init.sql`, `balances-api/scripts/sql/ddl_create_database.sql` (DDL de referência, DC1), `balances-api/scripts/k8s/app-configmap.yaml`, `balances-worker/scripts/sql/init.sql`, `ledger-events/scripts/sql/init.sql` e `ledger-events/scripts/k8s/configmap.yaml` para `account_id VARCHAR(36)`, sem criar novas migrations e sem migrar dados existentes; os seeds de `balances-api` e `balances-worker` usam `00000000-0000-4000-8000-000000000001` com `org_id` `org-1`. (RN-06, RN-07, RN-09, D3, D7, D9, DC1)
- **FR-014**: `infra-local/minikube/k6/configmap.yaml` deve usar `TEST_ACCOUNT_ID` com o UUID fixo em string e remover `Number(...)` de `account_id`; `infra-local/minikube/kong/README.md` deve usar UUID string nos exemplos; as coleções Postman devem ser regeneradas a partir dos OpenAPIs atualizados. (RN-07, D7, US5)
- **FR-015**: O `balances-api/api/openapi.yaml` deve subir para `4.0.0` com todo `account_id` como `type: string`, `format: uuid`, obrigatório em `AccountRequest` e sem a descrição de geração pelo servidor; o `ledger-events/api/openapi.yaml` deve subir para `2.0.0` com `account_id` string UUID nas entradas, filtros e respostas; exemplos usam UUIDs canônicos; READMEs atualizam o versionamento para `v4.0.0` e `v2.0.0`, mantendo `v2.1.0` e `v1.1.0` dos workers. (RN-11, D10, DC3)
- **FR-016**: O contrato do `card-api` externo deve ser documentado como retorno de `account_id` UUID em `POST /v1/cards/lookup`; o plano e as specs geradas do `authorizer-api` devem refletir `account_id` UUID string tanto no consumo do `card-api` quanto no repasse ao `balances-api`, sem implementar código do `card-api`. (RN-14, D6, DC2)
- **FR-017**: A convenção atual de erros deve ser mantida: `ERR0001` para formato inválido em path/query/bind ordinário, `ERR0002` para validação/ausência de `account_id` em DTOs, `ERR0003` para falha de caso de uso, erro de ferramenta MCP e `400 {"message":...}` no `ledger-events`. (D11)
- **FR-018**: As regras de negócio existentes de saldo, limites, status, idempotência de `correlation_id`, período/série diária, filtros, paginação, ordenação e isolamento por tenant devem permanecer inalteradas. (RN-12)
- **FR-019**: As specs históricas `001`–`005` do `balances-api` e equivalentes dos demais serviços devem permanecer preservadas; a mudança deve ser registrada na nova spec `006`, e a documentação vigente/diagramas afetados devem ser atualizados (incluindo `owner`, `source`, `revisado` nos diagramas estruturais). (RN-15, D12)

### Entidades e Contratos

#### API `balances-api` e MCP

| Contrato | Campo/parâmetro | Tipo | Obrigatório | Regra/comportamento |
|---|---|---|---|---|
| `POST /v1/balances/accounts` | `account_id` | string UUID | sim | Canônico, não nulo, normalizado para minúsculas; ausência/inválido/numérico/nulo → `400 ERR0002` |
| `PUT /v1/balances/accounts/{accountID}/limits` | `accountID` (path) | string UUID | sim | Inválido/numérico/nulo → `400 ERR0001` |
| `PUT /v1/balances/accounts/{accountID}/status` | `accountID` (path) | string UUID | sim | Inválido/numérico/nulo → `400 ERR0001` |
| `POST /v1/balances/accounts/entries` | `account_id` | string UUID | sim | Inválido/numérico/nulo/ausente → `400 ERR0002` |
| `GET /v1/balances/daily` | `account_id` (query) | string UUID | sim | Ausente/vazio → `400 ERR0002`; inválido/numérico/nulo → `400 ERR0001` |
| MCP `get_account` | `account_id` | string UUID | sim | Inválido/numérico/nulo/ausente → erro de ferramenta `isError: true`, sem chamar o caso de uso |
| Respostas `accounts` / `entries` / `daily` / MCP | `account_id` | string UUID | — | Sempre minúsculo |

- O shape restante das respostas, o envelope `{code, error}` e os headers `x-tenant`/`x-cid` permanecem iguais.
- `api/openapi.yaml` do `balances-api`: `info.version: 4.0.0`; `AccountRequest.account_id` `required` e `type: string`, `format: uuid`; `AccountID` path `type: string`, `format: uuid`; `EntryRequest.account_id`, `AccountResponse.account_id` e `DailyBalance.account_id` `type: string`, `format: uuid`; exemplos com `00000000-0000-4000-8000-000000000001` (ou UUIDs canônicos equivalentes) e remoção da descrição de geração pelo servidor.
- O smoke test `scripts/mcp-smoke-test.sh` usa `ACCOUNT_ID` padrão `00000000-0000-4000-8000-000000000001`, envia o valor entre aspas JSON como string e compara o retorno como string.

#### Eventos SNS/SQS e contratos dos serviços

- Eventos publicados pelo `balances-api` no `balances-sns-topic` (`create_account`, `update_account`, `process_entry`): `event_data.account_id` é string UUID canônica em minúsculas.
- `balances-worker`: projeta `daily_balances` com `account_id` string UUID; tabelas `account_id VARCHAR(36)`.
- `ledger-worker`: envia para `POST /v1/ledger/events` o JSON com `account_id` string UUID canônica; o contrato HTTP do `ledger-events` permanece com os demais campos (`processing_code`, `program_id`, `producer`, `amounts`, `fees`).
- `ledger-events`:
  - `POST /v1/ledger/events` — `account_id` string UUID obrigatório; resposta `201` com `account_id` string UUID; evento SNS publicado com `account_id` string UUID.
  - `GET /v1/ledger/events` — `account_id` query opcional string UUID; resposta `events[].account_id` string UUID; filtros/período/paginação/ordenação e isolamento por `x-tenant` inalterados.
  - `api/openapi.yaml` com `info.version: 2.0.0`, schemas/parâmetros de `account_id` `type: string`, `format: uuid`, exemplos com UUID canônico e exemplos de `400` para `account_id` inválido.
- `authorizer-api` (documentos): `POST {CARD_API_URL}/v1/cards/lookup` retorna `{"account_id": "00000000-0000-4000-8000-000000000001"}` (UUID string); `POST {BALANCES_API_URL}/v1/balances/accounts/entries` recebe `account_id` UUID string; sem exemplo numérico.
- `card-api` (externo): registro documental de que deve retornar `account_id` UUID em `POST /v1/cards/lookup`; o `authorizer-api` consome/repassa como string.

#### Persistência / schema

| Tabela / artefato | Antes | Depois |
|---|---|---|
| `balances-api` / `balances-worker` `accounts.account_id` | `bigint primary key` | `varchar(36) primary key` |
| `balances-api` / `balances-worker` `entries.account_id` | `bigint not null` | `varchar(36) not null` |
| `balances-api` / `balances-worker` `daily_balances.account_id` | `bigint not null` na PK `(date, account_id, org_id)` | `varchar(36) not null` na PK `(date, account_id, org_id)` |
| `ledger-events` `event.account_id` | `bigint not null` | `varchar(36) not null` |
| Seed local (`balances-api` e `balances-worker`) | conta `1` / `org-1` | conta `00000000-0000-4000-8000-000000000001` / `org-1` |
| Arquivos de schema | `scripts/sql/init.sql` (api/worker), `scripts/k8s/app-configmap.yaml` (api), `scripts/k8s/configmap.yaml` (ledger-events), `scripts/sql/ddl_create_database.sql` (api) | Todos atualizados para `VARCHAR(36)`; nenhuma migration nova; `scripts/sql/migrations/001` e `002` do `balances-api` preservadas como histórico |

#### Erros

| Situação | Status | Corpo |
|---|---|---|
| `account_id` ausente/vazio/malformado/numérico/nulo em `POST /v1/balances/accounts` ou `POST /v1/balances/accounts/entries` | `400` | `{"code":"ERR0002","error":"account_id must be a valid UUID"}` |
| `account_id` malformado/numérico/nulo no path de `/accounts/{accountID}/limits` ou `/status` | `400` | `{"code":"ERR0001","error":"account_id must be a valid UUID"}` |
| `account_id` malformado/numérico/nulo na query de `GET /v1/balances/daily` | `400` | `{"code":"ERR0001","error":"account_id must be a valid UUID"}` |
| `account_id` ausente/vazio na query de `GET /v1/balances/daily` | `400` | `{"code":"ERR0002","error":"account_id is required"}` |
| `account_id` inválido/nulo/numérico/ausente no MCP `get_account` | erro de ferramenta MCP | `isError: true`, sem chamar o caso de uso |
| `account_id` ausente/vazio/malformado/numérico/nulo em `POST /v1/ledger/events` | `400` | `{"message":"account_id must be a valid UUID"}` |
| `account_id` malformado/numérico/nulo no filtro `GET /v1/ledger/events` | `400` | `{"message":"account_id must be a valid UUID"}` |
| Mensagem SNS/SQS com `account_id` inválido/numérico/ausente nos workers | sem projeção/repasse válido | Comportamento de mensagem inválida do respectivo worker; sem fallback numérico |

### Requisitos Não Funcionais

- **NFR-001 (Arquitetura/constituição)**: A regra de dependência hexagonal deve ser mantida em todos os repositórios: `internal/core/**` não pode importar adapters, Echo, SDK de nuvem, `config`, driver MySQL nem transporte; `cmd/main.go` permanece a única raiz de composição; `make arch-check` deve passar. (constituição vigente, specs 005)
- **NFR-002 (Segurança/isolamento)**: UUID não substitui autenticação/autorização; `org_id` continua vindo exclusivamente de `x-tenant` nas rotas isoladas; o isolamento entre tenants é preservado; o MCP permanece somente-leitura, stateless e sem autenticação própria (piloto local), sem novas exposições. (RN-12, D13)
- **NFR-003 (Observabilidade)**: spans e logs que registram `account_id` passam a tratá-lo como string UUID; `x-cid` e `x-tenant` continuam propagados como hoje, sem novo dado sensível. (D13, docs/specs/004)
- **NFR-004 (Performance/limites)**: colunas `VARCHAR(36)` preservam PKs/índices existentes (`accounts(account_id)`, `daily_balances(date, account_id, org_id)`, `event(account_id)` nos filtros) e não adicionam endpoints; limites e paginação atuais (incluindo 3 meses de `GET /v1/ledger/events`) permanecem inalterados. (RN-08, RN-12)
- **NFR-005 (Configuração/ambiente)**: nenhuma nova variável de ambiente de aplicação é criada; `TEST_ACCOUNT_ID` do k6 é string UUID e o script deixa de aplicar `Number(...)`; seeds, smoke e exemplos do Kong usam o UUID fixo local. (D7, D13)
- **NFR-006 (Compatibilidade/versão)**: breaking change coordenada entre `balances-api` (`4.0.0`), `ledger-events` (`2.0.0`), `balances-worker`, `ledger-worker`, `infra-local`, `card-api` (externo) e `authorizer-api` (documental); sem parsing dual e sem migração de dados; `balances-worker` e `ledger-worker` mantêm `v2.1.0`/`v1.1.0`; specs históricas preservadas. (D2, D3, D10, D12, DC3)
- **NFR-007 (Verificação)**: testes devem ser herméticos (sem Docker/LocalStack/MockServer obrigatórios) e `go test ./...`, `go build ./...`, `go vet ./...`, `gofmt -l .` e `make arch-check` devem passar nos repositórios Go afetados. (AGENTS.md dos repos, constituição)

## Critérios de Sucesso

- **SC-001**: Nos endpoints de contas/entries do `balances-api`, UUID válido funciona com retorno em minúsculas e entrada ausente/inválida/numérica/nula retorna `400` com `ERR0002` (corpo) ou `ERR0001` (path), sem efeitos colaterais; o OpenAPI está em `4.0.0` e todos os `account_id` são `string`/`uuid`, sem exemplos numéricos. (FR-001..FR-005, FR-015)
- **SC-002**: `GET /v1/balances/daily` funciona com UUID e retorna `account_id` string; ausência/invalidez/numérico/nulo geram `ERR0002`/`ERR0001` conforme a tabela; série contínua, ordem, período e isolamento por tenant permanecem intactos. (FR-006, FR-018)
- **SC-003**: Eventos SNS do `balances-api` e do `ledger-events`, projeção do `balances-worker`, repasse do `ledger-worker` e `POST`/`GET /v1/ledger/events` usam `account_id` UUID string; entradas inválidas/nulas/numéricas/ausentes são rejeitadas sem fallback nem efeitos colaterais. (FR-007..FR-011)
- **SC-004**: MCP `get_account` aceita `account_id` string UUID, retorna o UUID normalizado, rejeita inválidos com `isError` sem chamar o caso de uso e o smoke script passa com o UUID fixo local. (FR-012)
- **SC-005**: Em ambiente local recriado, schemas (`init.sql`, ConfigMaps e DDL de referência) usam `VARCHAR(36)`, seeds têm `00000000-0000-4000-8000-000000000001`/`org-1`, k6/Kong/Postman e docs vigentes não têm `account_id` numérico residual, e não há migrations novas. (FR-013..FR-015, FR-019)
- **SC-006**: O plano e as specs geradas do `authorizer-api` descrevem `card-api` (`POST /v1/cards/lookup`) retornando UUID e o repasse ao `balances-api` como string UUID, sem exemplos numéricos; o `card-api` externo está documentado sem implementação no workspace. (FR-016)
- **SC-007**: `gofmt -l .`, `go test ./...`, `go build ./...`, `go vet ./...` e `make arch-check` passam em `balances-api`, `balances-worker`, `ledger-worker` e `ledger-events`; o Postman gerado a partir dos OpenAPIs contém `account_id` string UUID. (NFR-001, NFR-007, FR-014)
- **SC-008**: As specs históricas `001`–`005` do `balances-api` permanecem inalteradas; a spec `006` está indexada em `docs/specs/README.md`; documentação vigente e diagramas afetados foram atualizados com `owner`/`source`/`revisado`. (FR-019, D12)

## Diagramas

### Fluxo ponta a ponta com `account_id` UUID — FR-003, FR-005..FR-011

```mermaid
sequenceDiagram
    participant C as Cliente HTTP/Kong
    participant API as balances-api
    participant DB as MySQL balances
    participant SNS as balances-sns-topic
    participant BW as balances-worker
    participant LW as ledger-worker
    participant LE as ledger-events
    participant LDL as MySQL ledger
    participant SNS2 as events-sns-topic

    C->>API: POST /v1/balances/accounts (account_id UUID)
    API->>API: valida/normaliza UUID
    API->>DB: INSERT accounts (varchar 36)
    API->>SNS: create_account (account_id string UUID)
    SNS->>BW: evento create_account
    BW->>DB: projeta daily_balances (varchar 36)
    C->>API: POST /v1/balances/accounts/entries (account_id UUID)
    API->>DB: INSERT entries + UPDATE accounts
    API->>SNS: process_entry (account_id string UUID)
    SNS->>LW: evento process_entry
    LW->>LW: valida account_id UUID
    LW->>LE: POST /v1/ledger/events (account_id UUID)
    LE->>LDL: INSERT event (varchar 36)
    LE->>SNS2: evento (account_id UUID string)
    C->>API: GET /v1/balances/daily?account_id=UUID
    API->>DB: SELECT daily_balances
    API-->>C: 200 data[].account_id string UUID
```

### Validação de `account_id` nas bordas — FR-001, FR-002, FR-012, FR-017

```mermaid
flowchart TD
    IN[Entrada account_id] --> TRIM[Trim e parser UUID canônico]
    TRIM -->|ausente/vazio| E2[400 ERR0002 ou mensagem de campo obrigatório]
    TRIM -->|nil, numérico ou malformado| E1[400 ERR0001/ERR0002 conforme contrato ou erro de ferramenta MCP]
    TRIM -->|UUID válido| LOW[Normalizar para minúsculas]
    LOW --> OK[Persistir/publicar/responder como string UUID]
```

Diagramas estruturais afetados: `docs/model/03 - C4 - Domain.puml` (`balances-api`), `ledger-events/docs/model/03 - C4 - Domain.mmd` e `ledger-events/docs/model/05 - DER.mmd` (atualizados na implementação).

## Decisões Adotadas na Revisão

1. **Escopo completo do ecossistema**: `balances-api`, `balances-worker`, `ledger-worker`, `ledger-events`, `infra-local`, plano/specs do `authorizer-api` e registro documental do `card-api` externo. (D1, DC2)
2. **Breaking change total**: somente UUID; entradas numéricas rejeitadas; sem dual publish/parse. (D2, RN-05)
3. **Sem migração de dados**: volumes locais recriados e seeds em UUID; schema via `init.sql`, ConfigMaps e DDL de referência, sem migrations novas. (D3, D9, RN-06, RN-09, DC1)
4. **`account_id` obrigatório na criação**: enviado pelo cliente em `POST /v1/balances/accounts`; servidor apenas valida; OpenAPI corrigido. (D4, RN-03)
5. **Validação/normalização**: UUID canônico `8-4-4-4-12`, case-insensitive na entrada, minúsculo na saída/armazenamento, UUID nulo rejeitado. (D5, RN-01, RN-02)
6. **`card-api` externo e `authorizer-api`**: documentar `card-api` retornando UUID e atualizar plano e specs geradas do `authorizer-api`; sem implementar `card-api`. (D6, RN-14, DC2)
7. **UUID fixo local**: `00000000-0000-4000-8000-000000000001` com `org_id` `org-1` em seeds/scripts/docs locais. (D7, RN-07)
8. **Persistência**: colunas MySQL de `account_id` em `VARCHAR(36)`. (D8, RN-08)
9. **Versionamento**: `balances-api` `4.0.0` e `ledger-events` `2.0.0`; workers mantêm `v2.1.0` e `v1.1.0`. (D10, RN-11, DC3)
10. **Erros**: manter convenção atual (`ERR0001`/`ERR0002`/`ERR0003`, erro de ferramenta MCP, `400 {"message":"account_id must be a valid UUID"}` no `ledger-events`). (D11, RN-10)
11. **Documentação/histórico**: preservar specs históricas e atualizar docs vigentes, OpenAPI, diagramas e a nova spec `006`. (D12, RN-15)
12. **Critérios de aceite e identificação**: US1–US4 (P1) e US5–US6 (P2); slug `006-account-id-uuid-breaking`. (D13, D14)
