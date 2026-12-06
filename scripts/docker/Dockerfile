## build
FROM golang:1.27.1-alpine AS build

WORKDIR /app

# Módulo local do workspace, entregue via contexto nomeado "core-sdk"
# (docker compose additional_contexts / docker build --build-context).
COPY --from=core-sdk / /core-sdk

COPY go.mod go.sum ./
RUN go mod edit -replace github.com/clodoaldomarques/core-sdk=/core-sdk && \
    go mod download

COPY . .
RUN go mod edit -replace github.com/clodoaldomarques/core-sdk=/core-sdk && \
    CGO_ENABLED=0 GOOS=linux GOFLAGS=-mod=mod go build -ldflags="-s -w" -o /balances-api ./cmd

## deploy
FROM alpine:3.20

RUN apk add --no-cache ca-certificates tzdata

COPY --from=build /balances-api /balances-api

EXPOSE 5002

ENTRYPOINT [ "/balances-api" ]
