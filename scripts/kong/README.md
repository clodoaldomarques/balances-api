# Kong local (auth na borda)

Gateway DB-less usado para exercitar autenticação fora do serviço. O contrato é
o mesmo que você tinha com o Kong no trabalho: o serviço recebe `x-tenant` e
`x-cid` já prontos, e o gateway é o único ingress.

## Subir

```bash
make docker-up
# a API fica atrás do Kong em http://localhost:8000
```

O `balances-api` só publica a porta em `127.0.0.1:5002` para debug. O caminho
normal é passar pelo Kong.

## Gerar um token

```bash
TOKEN=$(./scripts/kong/gen-token.sh)
echo "$TOKEN"
```

O `kong.yml` define o consumidor `demo-tenant` (`custom_id: TN-12345678`) com a
chave HS256 `demo-key` / `super-secret-demo`.

## Testar

```bash
# 1) sem token -> 401 do gateway
curl -i -X POST http://localhost:8000/v1/balances/accounts \
  -H 'Content-Type: application/json' \
  -d '{"account_id":1,"org_id":"TN-12345678","limits":{"max_limit":100,"total_limit":100,"overdraft_limit":10},"balances":{"available":100,"savings":0,"blocked":0}}'

# 2) com token -> passa pelo gateway
curl -i -X POST http://localhost:8000/v1/balances/accounts \
  -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"account_id":1,"org_id":"TN-12345678","limits":{"max_limit":100,"total_limit":100,"overdraft_limit":10},"balances":{"available":100,"savings":0,"blocked":0}}'

# 3) tentando forjar o tenant: o Kong remove o header do cliente e injeta o do token
curl -i -X POST http://localhost:8000/v1/balances/accounts \
  -H "Authorization: Bearer $TOKEN" \
  -H 'x-tenant: TN-ATACANTE' \
  -H 'Content-Type: application/json' \
  -d '{"account_id":1,"org_id":"TN-12345678","limits":{"max_limit":100,"total_limit":100,"overdraft_limit":10},"balances":{"available":100,"savings":0,"blocked":0}}'

# 4) defesa em profundidade: chamada direta ao serviço sem tenant -> 401
curl -i -X POST http://127.0.0.1:5002/v1/balances/accounts \
  -H 'Content-Type: application/json' \
  -d '{"account_id":1,"org_id":"TN-12345678","limits":{"max_limit":100,"total_limit":100,"overdraft_limit":10},"balances":{"available":100,"savings":0,"blocked":0}}'
```

## Observações

- O mapeamento `x-tenant` vem de `$(headers['x-consumer-custom-id'])`, que o Kong
  injeta ao autenticar o consumidor. Use colchetes para headers com hífen:
  `$(headers.x-consumer-custom-id)` é interpretado como aritmética e derruba o
  plugin. Se você trocar a versão do Kong, valide o teste 3: o header precisa
  sair como `TN-12345678`, nunca como o valor enviado pelo cliente.
- Este arquivo é didático. Em produção, use um consumidor por tenant, rotação de
  chaves (RS256 com JWKS) e um IdP (Keycloak/Auth0) emitindo os tokens.
- O `jwt` do Kong OSS valida a assinatura, mas não expõe as claims como header.
  Para derivar o tenant de uma claim arbitrária, use um forward-auth próprio ou
  o `custom_id` do consumidor, como aqui.
