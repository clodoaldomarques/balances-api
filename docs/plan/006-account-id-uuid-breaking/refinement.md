# Refinamento: Migração do `account_id` de numérico para UUID em todo o ecossistema

**ID**: 006

**Slug**: 006-account-id-uuid-breaking

**Data**: 2026-12-27

**Repo**: github.com/clodoaldomarques/balances-api

**Status**: Planejamento concluído — spec/plan/tasks gerados em 2026-12-27

**Entrada**: @sdd-refine Bom dia OC, atualmente o balance-api recebe um account_id no formato numerico, ele é pratico para o desenvolvedor testar, mas pretendo muda-lo para uuid, e para todas as suas dependencias.

## História de Usuário

Como mantenedor do ecossistema Ledger, quero que o `account_id` seja um UUID canônico (e não um inteiro) em toda a API, eventos, persistência, ferramentas e serviços dependentes, para evitar identificadores sequenciais previsíveis e unificar a identidade das contas entre `balances-api`, workers, `ledger-events` e infraestrutura local.

## Objetivo e Valor

Substituir de forma **breaking** o `account_id` numérico (`int64`/`bigint`) por um UUID canônico em todo o ecossistema que o produz, transporta, persiste ou consulta: `balances-api`, `balances-worker`, `ledger-worker`, `ledger-events` e `infra-local` (seeds, k6, Kong/Postman e scripts locais), além de documentar o impacto no contrato externo do `card-api` e no plano do `authorizer-api`.

O sucesso é percebido quando:

- nenhum contrato HTTP, contrato MCP, evento SNS/SQS, payload para `ledger-events` ou schema MySQL aceita ou expõe `account_id` numérico;
- toda entrada de `account_id` é validada como UUID canônico não nulo e normalizada para minúsculas;
- seeds, scripts, smoke tests, k6, Postman e documentação vigente usam um UUID fixo documentado (`00000000-0000-4000-8000-000000000001`);
- `balances-api`, `balances-worker`, `ledger-worker` e `ledger-events` continuam funcionando juntos no fluxo de criação de conta, lançamento, projeção diária e consulta de eventos;
- a versão do contrato/release do `balances-api` sobe para `4.0.0` (major) e as specs históricas `001`–`005` permanecem preservadas.

## Contexto Atual

- **Specs relacionadas**: `001-regras-de-dominio`, `002-api-rest-de-contas`, `003-configuracao-e-infraestrutura`, `004-observabilidade-e-shutdown`, `005-hexagonal-adapters` (no `balances-api`); `006-consulta-saldo-por-periodo`, `007-api-consulta-saldo-por-periodo`, `008-seguranca-e-exposicao-da-api` (no `balances-worker`); `006-consulta-de-eventos` (no `ledger-events`).
- **Documentos de referência**: `docs/specs/constitution.md`, `docs/platform.md`, `docs/mcp.md`, `README.md`, `api/openapi.yaml`, `AGENTS.md` da raiz do workspace, `balances-api/scripts/sql/init.sql`, `balances-worker/scripts/sql/init.sql`, `ledger-events/scripts/sql/init.sql`, `infra-local/scripts/postman/README.md`.
- **Estado atual relevante**:
  - `balances-api`: `AccountID`, `Entry.AccountID`, eventos SNS (`create_account`, `update_account`, `process_entry`), DTOs HTTP (`accounts` e `daily`), adapters MySQL (`accounts`, `entries`, `daily_balances`), MCP `get_account` e OpenAPI usam `int64`/`integer int64`; o schema MySQL usa `bigint`; o seed cria a conta `1` / `org-1`; o OpenAPI declara `account_id` opcional na criação e diz que o servidor gera o identificador, mas o código não gera.
  - `balances-worker`: consome os eventos do `balances-api`, projeta `daily_balances` com `account_id bigint` e expõe `/` apenas para health (sem API de negócio).
  - `ledger-worker`: consome `process_entry` do SNS, usa `AccountID int64` e envia `account_id` para `POST /v1/ledger/events` do `ledger-events`.
  - `ledger-events`: `POST` e `GET /v1/ledger/events`, domínio, repositório MySQL, resposta HTTP e evento SNS usam `AccountID int64`; a coluna `event.account_id` é `bigint`; o filtro `account_id` na query string é inteiro `> 0`.
  - `infra-local`: `k6` usa `TEST_ACCOUNT_ID: "100000"` e converte com `Number(...)`; README do Kong usa `"account_id": 1`; coleções Postman são geradas a partir dos OpenAPIs dos serviços.
  - `auth-api`, `ledger-config` e o código atual do `authorizer-api` não usam `account_id`; o plano `authorizer-api/docs/plan/001-autorizacao-de-transacao/refinement.md` (DC4 e DC8) assume `account_id` numérico vindo do `card-api` e repassado ao `balances-api`. O `card-api` não está no workspace.
  - Não há `docs/plan/` no `balances-api`; o próximo ID livre é `006`.

## Escopo

### Incluído

- `balances-api`: domínio, portas, caso de uso, DTOs HTTP, validação, adapter MCP `get_account`, adapter MySQL, publicação SNS, OpenAPI `4.0.0`, `scripts/sql/init.sql`, `scripts/k8s/app-configmap.yaml`, `scripts/mcp-smoke-test.sh`, testes e docs vigentes (`README.md`, `docs/platform.md`, `docs/mcp.md`, diagramas/documentos que mencionem `account_id` numérico).
- `balances-worker`: eventos consumidos, domínio `Balance`, adapter MySQL, `scripts/sql/init.sql`, `scripts/k8s/configmap.yaml`, `scripts/docker/localstack/event.json`, testes, README/docs vigentes.
- `ledger-worker`: evento `process_entry` consumido, domínio `Event`, payload enviado ao `ledger-events`, testes, `scripts/docker/localstack/event.json`, README/docs vigentes.
- `ledger-events`: domínio `Event`/`EventFilter`, `POST /v1/ledger/events`, `GET /v1/ledger/events` (filtro `account_id`), repositório MySQL, resposta HTTP, evento SNS, schema (`scripts/sql/init.sql` e `scripts/k8s/configmap.yaml`), OpenAPI, testes, README/docs vigentes.
- `infra-local`: `minikube/k6/configmap.yaml`, `minikube/kong/README.md`, regeneração das coleções Postman a partir dos OpenAPIs atualizados.
- `authorizer-api`: atualização documental do plano existente (`docs/plan/001-autorizacao-de-transacao/refinement.md`) para refletir o contrato externo com UUID.
- `card-api`: registro documental da dependência externa — o `card-api` deve passar a retornar `account_id` UUID canônico em `POST /v1/cards/lookup` e receber o repasse do `authorizer-api` como UUID; nenhum código do `card-api` será implementado neste workspace.
- Mudança **breaking total**, sem aceitar `account_id` numérico em nenhum ponto.
- UUID canônico `8-4-4-4-12`, case-insensitive na entrada, normalizado para minúsculas na saída/armazenamento, rejeitando o UUID nulo `00000000-0000-0000-0000-000000000000`.
- `account_id` obrigatório e informado pelo cliente em `POST /v1/balances/accounts`; `account_id` obrigatório em lançamentos, paths, query de saldo diário, MCP e `POST /v1/ledger/events`; opcional apenas como filtro em `GET /v1/ledger/events`.
- Colunas MySQL de `account_id` como `VARCHAR(36)` com o UUID canônico em todas as tabelas afetadas.
- UUID fixo documentado para a conta de exemplo em seeds e scripts locais: `00000000-0000-4000-8000-000000000001` (`org-1`).
- Atualização de `scripts/sql/init.sql` e ConfigMaps de schema; **sem** novas migrations de dados e sem migração de linhas legadas.
- Bump de versão do contrato/release do `balances-api` para `4.0.0` (major) e dos contratos equivalentes dos demais serviços.

### Fora do escopo

- Implementar ou alterar código do `card-api` (não está no workspace).
- Implementar código novo no `authorizer-api`; apenas o plano/contrato documental existente é atualizado.
- Migrar dados numéricos existentes em MySQL ou preservar volumes locais antigos (volumes serão recriados).
- Janela de compatibilidade/retrocompatibilidade com `account_id` numérico ou parsing dual.
- Alterar `org_id`, `program_id`, `correlation_id`, `event_id`, `x-tenant`, `x-cid` ou outras regras de domínio, paginação, ordenação, idempotência e isolamento por tenant.
- Alterar `auth-api`, `ledger-config` ou `core-sdk` (não usam `account_id` no contrato atual).
- Adicionar autenticação ao MCP ou mudar seu caráter somente-leitura/piloto.
- Reescrever as specs históricas `001`–`005` do `balances-api` ou specs históricas equivalentes dos demais serviços.

## Atores e Sistemas

| Nome | Tipo (ator/sistema/banco/fila...) | Papel |
|---|---|---|
| Cliente HTTP / gateway Kong | ator/sistema | Envia `x-tenant`/JWT e `account_id` como UUID nos endpoints de contas, lançamentos e saldo diário |
| Cliente MCP / agente de IA | ator | Chama a ferramenta `get_account` com `account_id` UUID em string |
| Desenvolvedor local | ator | Executa `make up`, seeds, smoke MCP, k6 e Postman com o UUID fixo documentado |
| `balances-api` | sistema | Valida, persiste, publica eventos e consulta contas/saldos com `account_id` UUID |
| `balances-worker` | sistema | Consome eventos do `balances-api` e projeta `daily_balances` com UUID |
| `ledger-worker` | sistema | Consome `process_entry` do SNS e envia `account_id` UUID ao `ledger-events` |
| `ledger-events` | sistema | Persiste eventos contábeis com `account_id` UUID, consulta por filtro UUID e publica evento SNS com UUID |
| MySQL | banco | Armazena `accounts`, `entries`, `daily_balances` e `event` com `account_id VARCHAR(36)` |
| SNS / SQS | fila/mensageria | Transporta eventos com `event_data.account_id` em string UUID |
| `infra-local` | infraestrutura | Seeds, k6, Kong docs e Postman alinhados ao UUID |
| `card-api` | sistema externo | Dependência fora do workspace; deve retornar `account_id` UUID no lookup do cartão |
| `authorizer-api` | sistema/documentação | Plano existente atualizado para consumir e repassar `account_id` UUID |

## Fluxos e Comportamentos

### Fluxo principal

1. Um cliente chama `POST /v1/balances/accounts` com `account_id` UUID válido, `program_id`, `limits`, `balances` e `org_id` coerente com `x-tenant`.
2. O `balances-api` valida e normaliza o UUID para minúsculas, persiste a conta em `accounts.account_id VARCHAR(36)` e publica o evento `create_account` com `event_data.account_id` em string UUID.
3. Um cliente chama `POST /v1/balances/accounts/entries` com `account_id` UUID, `correlation_id`, `processing_code`, `org_id` e `impacts`; o `balances-api` persiste `entries.account_id` em `VARCHAR(36)`, atualiza a conta e publica `process_entry` com UUID.
4. O `balances-worker` consome o evento, projeta `daily_balances` com o mesmo UUID e o `balances-api` serve `GET /v1/balances/daily?account_id=00000000-0000-4000-8000-000000000001&from=...&to=...` retornando `account_id` em string UUID.
5. O `ledger-worker` consome `process_entry`, valida o UUID e envia `POST /v1/ledger/events` ao `ledger-events` com `account_id` UUID em string.
6. O `ledger-events` valida o UUID, persiste `event.account_id VARCHAR(36)`, publica o evento SNS com `account_id` UUID e permite `GET /v1/ledger/events?account_id=00000000-0000-4000-8000-000000000001` retornando o campo como string UUID.
7. Clientes MCP chamam `get_account` com `account_id` como string UUID e recebem o mesmo UUID na saída estruturada.

### Fluxos alternativos

- Quando o UUID chega em maiúsculas, ele é aceito e normalizado para minúsculas na persistência e em todas as respostas/eventos.
- Quando `account_id` é omitido em `GET /v1/ledger/events`, o filtro não é aplicado (comportamento atual preservado).
- Quando um serviço recebe um evento/mensagem com `account_id` inválido, numérico ou nulo, ele não é convertido silenciosamente; a mensagem é tratada como inválida conforme o comportamento atual de cada consumidor (sem projeção/repasse válido).
- Quando `account_id` é UUID válido porém de outro tenant em consultas isoladas por `x-tenant`, o isolamento atual é mantido (nenhum dado de outro tenant é retornado).

### Erros e exceções

| Situação | Comportamento esperado | Status/código (se houver) |
|---|---|---|
| `account_id` ausente/vazio em `POST /v1/balances/accounts` ou `POST /v1/balances/accounts/entries` | Rejeitar na validação do DTO; não persistir nem publicar | HTTP 400, `ERR0002` |
| `account_id` malformado, numérico ou nulo no corpo de `POST /accounts` ou `POST /accounts/entries` | Rejeitar na validação do DTO; não persistir nem publicar | HTTP 400, `ERR0002` |
| `account_id` malformado, numérico ou nulo no path de `/accounts/{accountID}/limits` ou `/status` | Rejeitar antes de chamar o caso de uso | HTTP 400, `ERR0001` |
| `account_id` malformado, numérico ou nulo na query de `GET /v1/balances/daily` | Rejeitar antes de chamar o caso de uso | HTTP 400, `ERR0001` |
| `account_id` ausente/vazio na query de `GET /v1/balances/daily` | Rejeitar antes de chamar o caso de uso | HTTP 400, `ERR0002` |
| `account_id` inválido/nulo/numérico no MCP `get_account` | Retornar erro da ferramenta (`isError: true`) sem chamar o caso de uso | Erro de ferramenta MCP |
| `account_id` inválido/nulo/numérico/ausente em `POST /v1/ledger/events` | Rejeitar na validação | HTTP 400, `{"message": "account_id must be a valid UUID"}` |
| `account_id` inválido/nulo/numérico/ausente no filtro `GET /v1/ledger/events` | Rejeitar na validação | HTTP 400 |
| Mensagem SNS/SQS com `account_id` inválido, numérico ou ausente | Tratar como mensagem inválida no consumidor; não aceitar fallback numérico | Comportamento de mensagem inválida do respectivo worker |

## Regras de Negócio e Casos Limite

| ID | Regra ou caso limite | Origem |
|---|---|---|
| RN-01 | `account_id` é um UUID canônico `8-4-4-4-12`; entrada case-insensitive, saída e armazenamento em minúsculas. | Confirmado pelo usuário (Rodada 2) |
| RN-02 | O UUID nulo `00000000-0000-0000-0000-000000000000` é inválido e deve ser rejeitado em todas as entradas. | Confirmado pelo usuário (Rodada 2) |
| RN-03 | `account_id` é obrigatório e informado pelo cliente em `POST /v1/balances/accounts`; o servidor não gera identificador. | Confirmado pelo usuário (Rodada 1) |
| RN-04 | `account_id` é obrigatório em `POST /v1/balances/accounts/entries`, no path de limits/status, na query de `GET /v1/balances/daily`, no MCP `get_account` e em `POST /v1/ledger/events`. Em `GET /v1/ledger/events` é filtro opcional. | Confirmado pelo usuário (Rondas 1 e 2) + contrato atual dos serviços |
| RN-05 | A mudança é breaking total: nenhum contrato, evento, query, persistência ou consumidor aceita `account_id` numérico nem faz parsing dual/fallback. | Confirmado pelo usuário (Rodada 1) |
| RN-06 | Não há migração de dados numéricos existentes; volumes locais são recriados com o novo schema e seeds em UUID. | Confirmado pelo usuário (Rodada 1) |
| RN-07 | O UUID fixo da conta de exemplo em seeds/scripts é `00000000-0000-4000-8000-000000000001` com `org_id` `org-1`, o mesmo entre os serviços locais. | Confirmado pelo usuário (Ronda 3) |
| RN-08 | As colunas MySQL de `account_id` usam `VARCHAR(36)` com o UUID canônico. | Confirmado pelo usuário (Rodada 2) |
| RN-09 | O schema é entregue atualizando `scripts/sql/init.sql` e os ConfigMaps de schema; não são criados novos arquivos de migration. | Confirmado pelo usuário (Rodada 3) |
| RN-10 | A convenção de erros atual é mantida: `ERR0001` para formato inválido em path/query, `ERR0002` para ausência/validação de DTO, `ERR0003` para falha do caso de uso; MCP retorna erro de ferramenta; `ledger-events` retorna 400 com `message`. | Confirmado pelo usuário (Rodada 3) |
| RN-11 | A versão do contrato/release do `balances-api` sobe para major `4.0.0`; o OpenAPI declara `account_id` como `type: string`, `format: uuid`. | Confirmado pelo usuário (Rodada 2) |
| RN-12 | Regras de negócio existentes de saldo, limites, status, idempotência de `correlation_id`, período/série diária, filtros, paginação, ordenação e isolamento por `x-tenant` permanecem inalteradas. | Derivado de `docs/specs/001`–`005`, `api/openapi.yaml` e specs dos serviços |
| RN-13 | Os eventos publicados pelo `balances-api` (`create_account`, `update_account`, `process_entry`) e pelo `ledger-events` carregam `account_id` como string UUID canônica. | Confirmado pelo usuário (Rodadas 1 e 2) + contrato atual |
| RN-14 | O `card-api` é dependência externa documentada: deve retornar `account_id` UUID em `POST /v1/cards/lookup`; o plano do `authorizer-api` deve refletir o repasse como UUID string, sem alterar código do `card-api` neste workspace. | Confirmado pelo usuário (Rodada 2) |
| RN-15 | As specs históricas `001`–`005` do `balances-api` permanecem como histórico congelado; README, `docs/platform.md`, `docs/mcp.md`, OpenAPI, diagramas/documentos vigentes e docs equivalentes dos demais serviços são atualizados. | Confirmado pelo usuário (Rodada 3) |

## Contratos e Dados

### Entrada / requisição (ou comando)

| Campo/parâmetro | Tipo | Obrigatório | Regra |
|---|---|---|---|
| `POST /v1/balances/accounts` — `account_id` | string UUID | sim | Canônico, não nulo, normalizado para minúsculas; antes era opcional/inteiro |
| `PUT /v1/balances/accounts/{accountID}/limits` — `accountID` (path) | string UUID | sim | Canônico, não nulo; inválido → 400 `ERR0001` |
| `PUT /v1/balances/accounts/{accountID}/status` — `accountID` (path) | string UUID | sim | Canônico, não nulo; inválido → 400 `ERR0001` |
| `POST /v1/balances/accounts/entries` — `account_id` | string UUID | sim | Canônico, não nulo; inválido/ausente → 400 `ERR0002` |
| `GET /v1/balances/daily` — `account_id` (query) | string UUID | sim | Canônico, não nulo; formato inválido → 400 `ERR0001`; ausente/vazio → 400 `ERR0002` |
| MCP `get_account` — `account_id` | string UUID | sim | Canônico, não nulo; inválido → erro da ferramenta |
| `POST /v1/ledger/events` — `account_id` | string UUID | sim | Canônico, não nulo; inválido/ausente → 400 |
| `GET /v1/ledger/events` — `account_id` (query) | string UUID | não | Quando presente, canônico e não nulo; inválido → 400 |
| Eventos SNS/SQS — `event_data.account_id` | string UUID | sim | Mesmo UUID canônico normalizado; produtores e consumidores atualizados em conjunto |
| Payload `ledger-worker` → `POST /v1/ledger/events` — `account_id` | string UUID | sim | Repassa o UUID recebido do evento, sem conversão numérica |

### Saída / resposta

- `balances-api` (`AccountResponse`, `PostAccountResponse`, `PutAccountResponse`), `GET /v1/balances/daily` (`DailyBalance.account_id`), MCP `get_account`, respostas de `POST`/`GET /v1/ledger/events` e eventos SNS/SQS expõem `account_id` como **string UUID canônica em minúsculas**.
- O restante do shape das respostas, ordenação, paginação, série contínua de saldos diários e envelope de erro `{code, error}` permanece igual.
- `api/openapi.yaml` do `balances-api` atualiza `info.version` para `4.0.0` e todos os schemas/parâmetros de `account_id` para `type: string`, `format: uuid`, com exemplo `00000000-0000-4000-8000-000000000001` onde fizer sentido; `api/openapi.yaml` do `ledger-events` também atualiza `account_id` para string UUID.
- Coleções Postman são regeneradas a partir dos OpenAPIs atualizados via `infra-local/scripts/postman/`.

### Eventos, integrações e headers

- `balances-sns-topic` / SQS: `create_account`, `update_account` e `process_entry` passam a publicar `event_data.account_id` como string UUID; `balances-worker` e `ledger-worker` consomem esse formato.
- `ledger-events`: `POST /v1/ledger/events` e `GET /v1/ledger/events` usam `account_id` UUID; o evento publicado no `events-sns-topic` carrega `account_id` UUID string.
- MCP `get_account`: argumento e saída usam `account_id` string UUID; permanece somente-leitura, stateless e sem autenticação própria.
- Headers `x-tenant` e `x-cid` não mudam; `org_id` continua vindo exclusivamente de `x-tenant` nas rotas isoladas por tenant.
- `authorizer-api` → `balances-api` (`POST /v1/balances/accounts/entries`) e `authorizer-api` ← `card-api` (`POST /v1/cards/lookup`): contratos documentados com `account_id` UUID string.

### Persistência / schema

| Tabela / artefato | Antes | Depois |
|---|---|---|
| `balances-api` / `balances-worker` `accounts.account_id` | `bigint primary key` | `varchar(36) primary key` |
| `balances-api` / `balances-worker` `entries.account_id` | `bigint not null` | `varchar(36) not null` |
| `balances-api` / `balances-worker` `daily_balances.account_id` | `bigint not null` na PK `(date, account_id, org_id)` | `varchar(36) not null` na PK `(date, account_id, org_id)` |
| `ledger-events` `event.account_id` | `bigint not null` | `varchar(36) not null` |
| Seed local | conta `1` / `org-1` | conta `00000000-0000-4000-8000-000000000001` / `org-1` |
| Arquivos | `scripts/sql/init.sql` e ConfigMaps de schema | Atualizados para o novo DDL/seed; nenhuma migration de dados nova |

### Erros e status

| Situação | Status/código | Corpo/mensagem |
|---|---|---|
| `POST /accounts` ou `POST /accounts/entries` com `account_id` ausente, vazio, malformado, nulo ou numérico | 400 / `ERR0002` | Envelope `{code: "ERR0002", error: "account_id must be a valid UUID"}` |
| Path de limits/status ou query de daily com `account_id` malformado, nulo ou numérico | 400 / `ERR0001` | Envelope `{code: "ERR0001", error: "account_id must be a valid UUID"}` |
| Query de daily sem `account_id`/vazio | 400 / `ERR0002` | Envelope `{code: "ERR0002", error: "account_id is required"}` |
| MCP `get_account` com `account_id` inválido/nulo/numérico | Erro de ferramenta MCP | `isError: true`, sem chamar o caso de uso |
| `ledger-events` `POST`/`GET` com `account_id` inválido/nulo/numérico/ausente | 400 | `{"message": "account_id must be a valid UUID"}` |

## Requisitos Não Funcionais

- **Segurança/isolamento**: `account_id` UUID não substitui autenticação/autorização; `org_id` continua derivado exclusivamente de `x-tenant` nas rotas isoladas por tenant e o isolamento existente entre tenants é preservado. MCP permanece sem autenticação própria (piloto local), sem novas exposições.
- **Observabilidade**: spans e logs que registram `account_id` passam a tratá-lo como string UUID; `x-cid` e `x-tenant` continuam propagados como hoje, sem novos dados sensíveis nos logs.
- **Performance/limites**: colunas `VARCHAR(36)` mantêm PK/índices existentes (`accounts(account_id)`, `daily_balances(date, account_id, org_id)`, `event(account_id)` nos filtros) sem novos endpoints; os limites e a paginação atuais (inclusive os 3 meses de `GET /v1/ledger/events`) permanecem inalterados.
- **Configuração/ambiente**: nenhuma nova variável de ambiente de aplicação; `TEST_ACCOUNT_ID` do k6 passa a ser uma string UUID e o script deixa de aplicar `Number(...)`; seeds, smoke scripts e exemplos do Kong usam o UUID fixo documentado.
- **Compatibilidade/retrocompatibilidade**: breaking change coordenada entre `balances-api`, `balances-worker`, `ledger-worker`, `ledger-events`, `infra-local`, `card-api` (externo) e `authorizer-api` (documental); sem parsing dual e sem migração de dados; release/contrato major `4.0.0`; specs históricas `001`–`005` preservadas e mudança registrada na nova spec/plano `006`.
- **Outros**: atualizar documentação vigente (`README.md`, `docs/platform.md`, `docs/mcp.md`, diagramas/documentos que citem `account_id` numérico, READMEs/OpenAPIs dos serviços afetados) e regenerar as coleções Postman; `go test ./...`, `go build ./...`, `go vet ./...` e `make arch-check` devem passar nos repositórios afetados.

## Critérios de Aceite Preliminares

### US1 — Contas e lançamentos HTTP com `account_id` UUID (Prioridade: P1)

Como cliente da Balances API, quero enviar e receber `account_id` como UUID em contas e lançamentos, para eliminar identificadores numéricos previsíveis dos contratos de escrita e leitura de contas.

**Por que esta prioridade**: é o contrato central do `balances-api` e base para eventos, projeção e integrações.

**Teste independente**: chamar os handlers HTTP com `httptest`/fake da porta e validar status, envelope de erro, corpo e argumentos repassados ao caso de uso.

**Cenários de aceitação**:

1. **Dado** um corpo válido com `account_id: "00000000-0000-4000-8000-000000000001"`, **Quando** `POST /v1/balances/accounts` é chamado, **Então** responde `201` com o mesmo `account_id` em minúsculas e persiste/publica o evento com string UUID.
2. **Dado** um `account_id` UUID em maiúsculas, **Quando** a conta é criada, **Então** é persistido e devolvido em minúsculas.
3. **Dado** um `POST /v1/balances/accounts` sem `account_id`, com `account_id` malformado, com o UUID nulo ou com um número, **Quando** a requisição chega, **Então** responde `400` com `ERR0002` e não persiste nem publica evento.
4. **Dado** um `account_id` válido no path, **Quando** `PUT /v1/balances/accounts/{accountID}/limits` ou `/status` é chamado, **Então** o fluxo de atualização funciona como antes; **Dado** um path malformado/nulo/numérico, **Então** responde `400` com `ERR0001` sem chamar o caso de uso.
5. **Dado** um `account_id` UUID válido, **Quando** `POST /v1/balances/accounts/entries` é chamado, **Então** responde `200` com `account_id` string UUID; **Dado** `account_id` ausente, malformado, nulo ou numérico, **Então** responde `400` com `ERR0002`.
6. **Dado** o `api/openapi.yaml` atualizado, **Quando** inspecionado, **Então** `info.version` é `4.0.0` e todo `account_id` de entrada/saída é `type: string`, `format: uuid`, sem exemplos numéricos.

### US2 — Consulta de saldo diário com `account_id` UUID (Prioridade: P1)

Como cliente autenticado, quero consultar `GET /v1/balances/daily` usando `account_id` UUID, para ler o read model de saldos diários com o novo identificador.

**Por que esta prioridade**: é a leitura de negócio principal que depende do read model projetado pelo `balances-worker`.

**Teste independente**: chamar `GET /v1/balances/daily` com fake de `RetrieveBalanceByPeriodUseCase` e validar query, status, corpo e isolamento por tenant.

**Cenários de aceitação**:

1. **Dado** `account_id=00000000-0000-4000-8000-000000000001`, `from` e `to` válidos e `x-tenant`, **Quando** a requisição chega, **Então** responde `200` com `data[].account_id` em string UUID canônica, mantendo ordem crescente, série contínua e regras de período atuais.
2. **Dado** `account_id` ausente ou vazio, **Quando** a requisição chega, **Então** responde `400` com `ERR0002` e não chama o caso de uso.
3. **Dado** `account_id` malformado, numérico ou o UUID nulo, **Quando** a requisição chega, **Então** responde `400` com `ERR0001` e não chama o caso de uso.
4. **Dado** um UUID de outro tenant, **Quando** a consulta usa o `x-tenant` do chamador, **Então** o isolamento atual por tenant é mantido e nenhum dado de outro tenant é retornado.

### US3 — Eventos SNS/SQS e consumidores com `account_id` UUID (Prioridade: P1)

Como mantenedor do fluxo assíncrono, quero que eventos e consumidores usem `account_id` UUID, para que projeção diária e registro contábil continuem coerentes entre os serviços.

**Por que esta prioridade**: eventos são a fronteira entre `balances-api`, workers e `ledger-events`; um desalinhamento quebra o fluxo ponta a ponta.

**Teste independente**: testes unitários de domínio/adapters e integração local via Docker Compose/LocalStack com uma conta semeada em UUID.

**Cenários de aceitação**:

1. **Dado** uma conta criada ou lançamento aplicado no `balances-api`, **Quando** o evento SNS é publicado, **Então** `event_data.account_id` é uma string UUID canônica.
2. **Dado** um evento com `account_id` UUID, **Quando** o `balances-worker` o consome, **Então** projeta `daily_balances.account_id` como `VARCHAR(36)` com o mesmo UUID e o `GET /v1/balances/daily` o devolve em string.
3. **Dado** um `process_entry` com `account_id` UUID, **Quando** o `ledger-worker` o consome, **Então** valida o UUID e envia `POST /v1/ledger/events` com `account_id` string; **Dado** um UUID inválido/nulo/numérico, **Então** a mensagem é tratada como inválida sem fallback numérico.
4. **Dado** um `account_id` UUID válido, **Quando** `POST /v1/ledger/events` é chamado, **Então** responde `201` com `account_id` UUID string e persiste em `event.account_id VARCHAR(36)`; **Dado** ausente, malformado, nulo ou numérico, **Então** responde `400` com `{"message": "account_id must be a valid UUID"}`.
5. **Dado** o filtro opcional `account_id=00000000-0000-4000-8000-000000000001` válido em `GET /v1/ledger/events`, **Quando** a consulta é feita, **Então** filtra pelo UUID e retorna `account_id` em string; **Dado** filtro inválido/nulo/numérico/ausente quando presente, **Então** responde `400`, mantendo paginação, ordenação e isolamento por `x-tenant`.
6. **Dado** um evento persistido no `ledger-events`, **Quando** ele é publicado no SNS, **Então** o payload contém `account_id` como string UUID canônica.

### US4 — MCP `get_account` com `account_id` UUID (Prioridade: P1)

Como cliente MCP/agente de IA, quero consultar `get_account` com `account_id` em string UUID, para manter a ferramenta somente-leitura alinhada ao novo identificador.

**Por que esta prioridade**: a ferramenta expõe o contrato de leitura do `balances-api` a clientes MCP e quebraria imediatamente com o novo formato.

**Teste independente**: testes do adapter MCP com transporte in-memory e smoke test contra a stack local.

**Cenários de aceitação**:

1. **Dado** `account_id` string UUID válido e `org_id`, **Quando** `tools/call` de `get_account` é executado, **Então** a saída estruturada contém o mesmo `account_id` em string UUID canônica.
2. **Dado** `account_id` malformado, nulo, numérico ou ausente, **Quando** a ferramenta é chamada, **Então** retorna erro de ferramenta (`isError: true`) sem chamar o caso de uso.
3. **Dado** o script `scripts/mcp-smoke-test.sh`, **Quando** executado contra a stack com o seed local, **Então** envia `account_id` como string `00000000-0000-4000-8000-000000000001` e valida o retorno com sucesso.
4. **Dado** o contrato/documentação do MCP atualizado, **Quando** consultado, **Então** `account_id` aparece como string UUID e o caráter somente-leitura/stateless/sem autenticação própria permanece documentado.

### US5 — Infraestrutura local, seeds, scripts e documentação (Prioridade: P2)

Como desenvolvedor local, quero seeds, scripts, k6, Kong, Postman e documentação usando o UUID fixo, para conseguir testar o ecossistema sem identificadores numéricos residuais.

**Por que esta prioridade**: garante experiência de desenvolvimento e evidências coerentes, sem bloquear o núcleo funcional P1.

**Teste independente**: recriar volumes (`make down`/`make up`) e executar smoke MCP, fluxo k6 e inspeção do Postman/documentação.

**Cenários de aceitação**:

1. **Dado** um ambiente local recriado, **Quando** os volumes são inicializados, **Então** `accounts`, `entries` e `daily_balances` (nos bancos dos serviços) são criados com `account_id VARCHAR(36)` e a conta de exemplo existe com `account_id` `00000000-0000-4000-8000-000000000001` e `org_id` `org-1`.
2. **Dado** `scripts/sql/init.sql` e os ConfigMaps de schema, **Quando** comparados, **Então** o DDL/seed estão alinhados e não há novos arquivos de migration de dados.
3. **Dado** o k6 configurado, **Quando** os testes enviam eventos, **Então** `TEST_ACCOUNT_ID` é o UUID fixo em string e o payload não usa `Number(...)`.
4. **Dado** os exemplos do Kong (`infra-local/minikube/kong/README.md`), **Quando** executados, **Então** usam `account_id` UUID em string, incluindo `GET /v1/balances/daily`.
5. **Dado** as coleções Postman geradas, **Quando** regeneradas a partir dos OpenAPIs, **Então** os exemplos de `account_id` em `balances-api` e `ledger-events` são string UUID.
6. **Dado** o README, `docs/platform.md`, `docs/mcp.md` e docs equivalentes dos serviços afetados, **Quando** revisados, **Então** descrevem `account_id` UUID, versão `4.0.0` do contrato e o UUID fixo local; as specs históricas `001`–`005` permanecem intactas.

### US6 — Contrato externo `card-api` e plano do `authorizer-api` (Prioridade: P2)

Como mantenedor do ecossistema, quero que o contrato externo do `card-api` e o plano do `authorizer-api` documentem `account_id` UUID, para evitar que um contrato numérico residual quebre a autorização futuramente.

**Por que esta prioridade**: é uma dependência externa/documental que não bloqueia o núcleo do `balances-api`, mas precisa ficar explícita para consistência do ecossistema.

**Teste independente**: revisão do plano `authorizer-api/docs/plan/001-autorizacao-de-transacao/refinement.md` e dos documentos de contrato do `card-api`/`balances-api`.

**Cenários de aceitação**:

1. **Dado** o plano do `authorizer-api`, **Quando** consultado, **Então** o contrato do `card-api` (`POST /v1/cards/lookup`) descreve `{"account_id": "00000000-0000-4000-8000-000000000001"}` como string UUID canônica, sem exemplo numérico.
2. **Dado** o mesmo plano, **Quando** o contrato do `balances-api` (`POST /v1/balances/accounts/entries`) é descrito, **Então** `account_id` é repassado como string UUID, coerente com o OpenAPI `4.0.0`.
3. **Dado** a documentação/plano do ecossistema, **Quando** consultada, **Então** o `card-api` é registrado como dependência externa que precisa retornar UUID, sem implementação de código do `card-api` neste workspace.

## Decisões Confirmadas

| # | Decisão | Origem |
|---|---|---|
| D1 | Escopo: ecossistema completo — `balances-api`, `balances-worker`, `ledger-worker`, `ledger-events`, `infra-local`, atualização documental do plano do `authorizer-api` e registro do contrato externo do `card-api`. | Confirmado pelo usuário (Rodada 1, 2026-12-27) |
| D2 | Breaking change total, sem compatibilidade/janela de transição com `account_id` numérico. | Confirmado pelo usuário (Rodada 1, 2026-12-27) |
| D3 | Sem migração de dados numéricos existentes; volumes locais são recriados com schema e seeds em UUID. | Confirmado pelo usuário (Rodada 1, 2026-12-27) |
| D4 | Em `POST /v1/balances/accounts`, `account_id` é obrigatório e enviado pelo cliente; o servidor valida e não gera o identificador. | Confirmado pelo usuário (Rodada 1, 2026-12-27) |
| D5 | UUID canônico `8-4-4-4-12`, case-insensitive na entrada, normalizado para minúsculas na saída/armazenamento, rejeitando o UUID nulo. | Confirmado pelo usuário (Rodada 2, 2026-12-27) |
| D6 | `card-api` é dependência externa documentada (deve retornar `account_id` UUID); atualizar `docs/plan/001-autorizacao-de-transacao/refinement.md` do `authorizer-api`, sem implementar `card-api` neste workspace. | Confirmado pelo usuário (Rodada 2, 2026-12-27) |
| D7 | UUID fixo da conta de exemplo em seeds/scripts locais: `00000000-0000-4000-8000-000000000001` com `org-1`. | Confirmado pelo usuário (Rodada 3, 2026-12-27) |
| D8 | Colunas MySQL de `account_id` como `VARCHAR(36)` com o UUID canônico. | Confirmado pelo usuário (Rodada 2, 2026-12-27) |
| D9 | Entregar schema apenas atualizando `scripts/sql/init.sql` e ConfigMaps de schema; sem novos arquivos de migration. | Confirmado pelo usuário (Rodada 3, 2026-12-27) |
| D10 | Bump de versão major para `4.0.0` no contrato/release do `balances-api` (e equivalentes nos demais contratos). | Confirmado pelo usuário (Rodada 2, 2026-12-27) |
| D11 | Manter a convenção atual de erros: `ERR0001` para formato inválido em path/query, `ERR0002` para ausência/validação de DTO, `ERR0003` para falha do caso de uso; MCP retorna erro de ferramenta; `ledger-events` retorna `400` com `{"message": "account_id must be a valid UUID"}`. | Confirmado pelo usuário (Rodada 3, 2026-12-27) |
| D12 | Preservar specs históricas `001`–`005` como congeladas e atualizar apenas documentação vigente/OpenAPI/diagramas e registrar a mudança na nova spec/plano `006`. | Confirmado pelo usuário (Rodada 3, 2026-12-27) |
| D13 | Critérios de aceite divididos em US1–US4 (P1) e US5–US6 (P2), conforme proposta aprovada. | Confirmado pelo usuário (Rodada 4, 2026-12-27) |
| D14 | ID/slug do refinamento: `006-account-id-uuid-breaking`, arquivo em `docs/plan/006-account-id-uuid-breaking/refinement.md`. | Confirmado pelo usuário (Rodada 4, 2026-12-27) |

## Decisões Complementares (sdd-plan)

| # | Data | Pergunta | Decisão do usuário |
|---|---|---|---|
| DC1 | 2026-12-27 | O DDL de referência `scripts/sql/ddl_create_database.sql` (ainda com `account_id bigint`, não é migration) deve ser atualizado junto com `init.sql` e ConfigMaps? | Atualizar também para `varchar(36)`, sem criar migrations, para não restar schema numérico residual. |
| DC2 | 2026-12-27 | Além de `authorizer-api/docs/plan/001-autorizacao-de-transacao/refinement.md`, atualizar também as specs geradas em `authorizer-api/docs/specs/001-autorizacao-de-transacao/{spec,plan,tasks}.md`, que contêm `{"account_id": 123}` e “account_id inteiro”? | Atualizar o plano e as specs geradas do `authorizer-api` para `account_id` UUID string, evitando contrato numérico residual. |
| DC3 | 2026-12-27 | Quais serviços têm bump de versão major nesta mudança breaking? | `balances-api` `4.0.0` e `ledger-events` `2.0.0` (contratos que expõem `account_id` no OpenAPI); `balances-worker` e `ledger-worker` mantêm as versões atuais (`v2.1.0` e `v1.1.0`). |

### Decisões Técnicas Delegadas ao `sdd-plan`

Conforme autorizado em "Pendências em Aberto", o `sdd-plan` decidiu, sem alterar D1–D14:

| # | Decisão | Registro |
|---|---|---|
| DT1 | Representação interna de `account_id` como `string` canônica em domínio, portas, DTOs, eventos e persistência, validada por helper com `github.com/google/uuid`, rejeitando `uuid.Nil` e normalizando para minúsculas. | `docs/specs/006-account-id-uuid-breaking/plan.md` (Decisões de Implementação) |
| DT2 | Mensagem única `account_id must be a valid UUID` no `ledger-events` para `account_id` ausente ou inválido/nulo/numérico em `POST`/`GET /v1/ledger/events`. | `docs/specs/006-account-id-uuid-breaking/plan.md` (Decisões de Implementação) |

## Perguntas e Respostas do Refinamento

| Rodada | Pergunta | Resposta do usuário |
|---|---|---|
| 1 | Quais dependências entram no escopo (além do `balances-api`)? | Ecossistema completo, incluindo atualizar o plano do `authorizer-api` e documentar o contrato do `card-api` (fora do workspace). |
| 1 | A mudança será breaking ou terá janela de compatibilidade? | Breaking change total. |
| 1 | Existem dados numéricos em MySQL que precisam ser migrados para UUID? | Sem migração de dados; volumes recriados com seeds em UUID. |
| 1 | Como gerar/aceitar `account_id` UUID no `POST /v1/balances/accounts`? | Obrigatório, enviado pelo cliente; o servidor apenas valida. |
| 2 | Regra de validação/normalização do UUID? | Canônico `8-4-4-4-12`, case-insensitive na entrada, minúsculo na saída, rejeitando o UUID nulo. |
| 2 | Como tratar o `card-api` externo no escopo? | Dependência externa documentada; atualizar o plano do `authorizer-api`, sem implementar `card-api`. |
| 2 | Como ficam seeds e scripts locais? | UUID fixo documentado em todos os seeds/scripts: `00000000-0000-4000-8000-000000000001`. |
| 2 | Tipo de coluna MySQL para `account_id`? | `VARCHAR(36)`/`CHAR(36)`; definido `VARCHAR(36)` com UUID canônico. |
| 2 | Incluir bump de versão major? | Sim, major `v4.0.0`. |
| 3 | Mapeamento de erro para `account_id` inválido? | Manter convenção atual (`ERR0001`/`ERR0002`, erro de ferramenta MCP, `400` com `message` no `ledger-events`). |
| 3 | Qual UUID fixo usar no seed local? | `00000000-0000-4000-8000-000000000001`. |
| 3 | Como entregar a mudança de schema sem migração de dados? | Apenas `scripts/sql/init.sql` e ConfigMaps de schema; sem novas migrations. |
| 3 | O que fazer com as specs `001`–`005` e docs atuais? | Preservar specs históricas; atualizar README, `platform.md`, `mcp.md`, OpenAPI, diagramas/docs vigentes e registrar na nova spec `006`. |
| 4 | Confirma o ID e slug? | `006-account-id-uuid-breaking`. |
| 4 | Confirma a divisão e prioridades dos critérios de aceite? | Aceitar proposta: US1–US4 (P1), US5–US6 (P2). |

## Premissas e Dependências

- Os repositórios do ecossistema são independentes; a mudança breaking exige versões/imagens coordenadas de `balances-api`, `balances-worker`, `ledger-worker` e `ledger-events`, além dos artefatos de `infra-local`.
- O `card-api` não está no workspace; a mudança de contrato dele é uma dependência externa documentada e precisa ser implementada no repositório próprio antes de habilitar o fluxo do `authorizer-api` que consome `account_id`.
- As coleções Postman são geradas por `infra-local/scripts/postman/` a partir dos OpenAPIs; devem ser regeneradas após atualizar `api/openapi.yaml` e o OpenAPI do `ledger-events`.
- `github.com/google/uuid` já é dependência dos serviços Go do ecossistema (usado para `event_id`/`correlation_id`), servindo de base para validação/normalização; a decisão de representação interna (`string` ou `uuid.UUID`) fica para o `sdd-plan`/implementação.
- Não há dados de produção a preservar (confirmado pelo usuário); bases locais são recriadas.
- A versão `4.0.0` deve ser refletida no `api/openapi.yaml` e no README do `balances-api`; os demais serviços devem atualizar seus contratos/documentos de forma coerente.

## Pendências em Aberto

Nenhuma pendência bloqueante. Detalhes de implementação (por exemplo, representação interna do UUID no domínio Go e redação exata de mensagens de validação do `ledger-events` para campo ausente) podem ser decididos pelo `sdd-plan` sem alterar as decisões confirmadas.

## Referências

- `docs/specs/constitution.md`
- `docs/specs/platform.md`
- `docs/platform.md`
- `docs/mcp.md`
- `README.md`
- `api/openapi.yaml`
- `docs/specs/001-regras-de-dominio/spec.md`
- `docs/specs/002-api-rest-de-contas/spec.md`
- `docs/specs/003-configuracao-e-infraestrutura/spec.md`
- `docs/specs/004-observabilidade-e-shutdown/spec.md`
- `docs/specs/005-hexagonal-adapters/spec.md`
- `scripts/sql/init.sql`, `scripts/sql/migrations/`, `scripts/k8s/app-configmap.yaml`, `scripts/mcp-smoke-test.sh`
- `../balances-worker/docs/specs/006-consulta-saldo-por-periodo/spec.md`, `../balances-worker/docs/specs/007-api-consulta-saldo-por-periodo/spec.md`, `../balances-worker/docs/specs/008-seguranca-e-exposicao-da-api/plan.md`
- `../ledger-events/docs/specs/006-consulta-de-eventos/spec.md`, `../ledger-events/api/openapi.yaml`, `../ledger-events/scripts/sql/init.sql`
- `../ledger-worker/internal/adapters/inbound/sqs/types.go`, `../ledger-worker/internal/adapters/outbound/ledger-api/types.go`
- `../infra-local/minikube/k6/configmap.yaml`, `../infra-local/minikube/kong/README.md`, `../infra-local/scripts/postman/README.md`
- `../authorizer-api/docs/plan/001-autorizacao-de-transacao/refinement.md`

## Próximo Passo

Executar a skill `sdd-implement` com entrada `docs/specs/006-account-id-uuid-breaking/`.

> Este arquivo permanece em `docs/plan/006-account-id-uuid-breaking/refinement.md` até a conclusão do `sdd-implement`; a exclusão só acontece após a implementação, mediante solicitação/confirmação do usuário.
