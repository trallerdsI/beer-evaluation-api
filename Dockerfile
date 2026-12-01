# Build stage otimizado com cache de módulos via BuildKit
FROM golang:1.27.4-bookworm AS builder

RUN apt-get update && apt-get install -y --no-install-recommends \
    git ca-certificates \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /app

COPY go.mod go.sum ./
RUN --mount=type=cache,target=/root/.cache/go-build go mod download

COPY . .

ARG VERSION=dev
RUN go version && go env && \
    go vet ./... && \
    go build -v -trimpath -buildvcs=false \
    -ldflags="-s -w -X main.Version=${VERSION}" \
    -o main ./cmd/server

# Final stage: imagem mínima funcional para garantir execução do binário
FROM debian:bookworm-slim

RUN apt-get update && apt-get install -y --no-install-recommends \
    ca-certificates \
    && rm -rf /var/lib/apt/lists/* && \
    update-ca-certificates

WORKDIR /

COPY --from=builder /app/main /main

RUN chmod +x /main && ls -la /main

EXPOSE 8080

CMD ["/main"]
