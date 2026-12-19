docker-up:
	docker compose up -d --build

docker-down:
	docker compose down -v

docker-logs:
	docker compose logs -f $(service)

up: docker-up

down: docker-down

logs:
	docker compose logs $(service)

run:
	@set -a; [ -f .env ] && . ./.env; set +a; go run cmd/main.go

# Aplica somente os manifests. Os recursos AWS do lab são provisionados pelo
# infra-local (`make provision`); o Terraform abaixo é referência para AWS real.
apply:
	kubectl apply -f scripts/k8s/

destroy:
	kubectl delete -f scripts/k8s/ --ignore-not-found

restart: destroy apply

terraform:
	@if [ ! -d "scripts/terraform/.terraform" ]; then \
		terraform -chdir=scripts/terraform/ init;\
	fi
	until nc -z 192.168.67.2 30002; do echo waiting for localstack; sleep 2; done;
	terraform -chdir=scripts/terraform/ plan
	terraform -chdir=scripts/terraform/ apply -auto-approve

test:
	go test ./... -coverprofile cover.out
	go tool cover -html=cover.out

arch-check:
	@bash scripts/check-architecture.sh

mcp-smoke:
	@bash scripts/mcp-smoke-test.sh

.PHONY: docker-up docker-down docker-logs up down logs run apply destroy restart terraform test arch-check mcp-smoke
