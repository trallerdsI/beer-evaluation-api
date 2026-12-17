# Beer Evaluation API

A modern, scalable REST API for managing beer reviews and ratings built with Go.

## Features

- 🍺 Comprehensive beer catalog management
- 💬 User comments and ratings (persisted as JSONB embedded in the beer)
- 🔍 Advanced search with filters and 409 similarity prevention
- 📊 Admin analytics (`/admin/stats`) and user personal stats (`/users/me/stats`)
- 🔐 Authentication and authorization (JWT HS256 + OAuth2/OIDC RS256)
- 📝 Swagger documentation
- ⚡ Go 1.27 native `net/http` routing (no external router dependency)
- 🛡️ Rate limiting (429), CORS, gzip/brotli compression, request ID tracing
- 🔔 Push subscriptions (Web Push / Push API and FCM token registration)
- 🔄 Event store com persistência PostgreSQL e cache Redis (TTL + fonte da verdade)
- 🛡️ Moderação de conteúdo (reports, deletion requests, admin resolve)
- 📈 Observabilidade completa (Prometheus + Grafana + Alertas)

## Architecture

The application follows clean architecture principles with the following layers:

```text
github.com/trallerdsI/beer-evaluation-api/
├── cmd/
│   └── server/          # Application entry point
├── internal/
│   ├── app/             # Wiring (DI), DB init, migrations, router
│   ├── beer/            # Beer domain
│   │   ├── delivery/    # HTTP handlers
│   │   ├── repository/  # Data access layer
│   │   ├── usecase/     # Business logic
│   │   └── model/       # Domain models
│   ├── user/            # User domain
│   │   ├── delivery/
│   │   ├── repository/
│   │   ├── usecase/
│   │   └── model/
│   ├── monitoring/      # Health + stats controllers
│   ├── moderation/      # Moderation domain (reports, deletion requests)
│   ├── events/          # Event store (Redis ZSET + PostgreSQL fallback)
│   ├── comment/         # Comment domain model
├── pkg/
│   ├── middleware/      # HTTP middleware (auth, metrics, request-id, CORS, compression, rate-limit)
│   ├── auth/            # JWT helpers (HS256 session + RS256 OIDC validation)
│   ├── errors/          # RFC 7807 Problem Details
│   ├── response/        # HTTP response helpers
│   ├── metrics/         # Prometheus metrics + serverless detection
│   ├── uuid/            # UUIDv7 generator (stdlib, RFC 9562)
│   ├── validation/      # Custom validators (flavor, aroma, color, etc.)
```

## Tech Stack

- **Go 1.27** — `net/http` native routing (`log/slog`); **zero-dependency** where possible (UUIDv7 stdlib)
- **PostgreSQL 16 (Supabase)** com `lib/pq`
- **golang-jwt/v5** — HS256 session tokens + RS256 OIDC validation (exceção à regra Zero-Dependency)
- **go-playground/validator/v10** — validação de domínio
- **bluemonday** — sanitização HTML (XSS)
- **Prometheus client_golang** — métricas
- **testify** — mocks e assertions em testes

## Conformidade RFC

A API segue estes RFCs (12 de 12 implementados):

| RFC | Tópico | Estado |
| ----- | -------- | -------- |
| 9110 | HTTP Semântics | ✅ |
| 9111 | HTTP Caching (ETag/304/Cache-Control/Vary) | ✅ |
| 7519 | JWT (tokens de auth) | ✅ |
| 6750 | Bearer token no `Authorization` | ✅ |
| 9457 | Problem Details (erro único, `application/problem+json`) | ✅ |
| 8259 | JSON (UTF-8, `application/json`) | ✅ |
| 9562 | UUIDv7 (IDs de domínio, gerados na app) | ✅ |
| 6455 | SSE (tempo real; WebSocket rejeitado — ver Decisões) | ✅ |
| 8288 | Web Linking (`Link` header em listas paginadas) | ✅ |
| 6749 | OAuth2 / OIDC (login social Google/Apple via id_token RS256+JWKS) | ✅ |
| 8030 | Web Push | ✅ |

## Modelo de Dados

- **`beers`** — Catálogo de cervejas com `style`, `taste`, `aroma`, `color`, `body`, `carbonation`, `finish`
- **`comments`** — JSONB embutido em `beers` (modelo documento, não tabela separada)
- **`beerUsers`** — Utilizadores com `role` (`user`/`admin`), `provider` (local/google/apple), `external_sub`
- **`push_subscriptions`** — Subscrições Web Push por utilizador
- **`fcm_tokens`** — Tokens Firebase Cloud Messaging por utilizador
- **`beer_events`** — Eventos de domínio (criado/atualizado/deletado/comentário) para fallback quando o Redis expira; retenção PostgreSQL de 90 dias
- **`beer_reports`** — Reports de conteúdo inadequado
- **`beer_deletion_requests`** — Solicitações de exclusão de cerveja

## Decisões de Arquitetura

- **Banco como fonte da verdade:** `DB_RESET_SCHEMA=true` (opt-in) recria o esquema a cada arranque via `internal/app/migrations/000_reset.sql`. Por padrão, apenas migrations incrementais são aplicadas.
- **Login social (RFC 6749 / OIDC):** `POST /api/v1/users/oauth` recebe `provider` + `id_token` (JWT RS256 do Google/Apple). Valida contra JWKS do IdP com cache e faz upsert em `beerUsers` por `(provider, external_sub)`. Devolve JWT HS256 de sessão.
- **Migrações embutidas (`go:embed`):** os ficheiros SQL vivem em `internal/app/migrations/` e são embutidos no binário.
- **Ligação ao Supabase (IPv4):** o host direto `db.<ref>.supabase.co` só resolve para IPv6. A resolução de DSN reescreve automaticamente para o pooler IPv4 `aws-0-<region>.pooler.supabase.com` e força `default_query_exec_mode=simple_protocol`.
- **RLS no Supabase:** `enable_rls.sql` ativa Row Level Security em `beers`/`beerUsers`. O backend usa service-role key (bypass RLS).
- **SSE sobre WebSocket (RFC 6455):** tempo real via Server-Sent Events (multiplexa sobre HTTP/2). WebSocket só para chat bidirecional privado, fora de escopo.
- **Rate Limiter:** cleanup lazy de chaves expiradas no map `hits` para evitar OOM em serverless.
- **Contrato de erro RFC 7807:** `code` estável (snake_case) + `detail` + `instance` (caminho da rota). O Flutter mapeia `code` para `DSLanguageError` / `DSLanguageFeedback`.
- **Event Store (PostgreSQL + Redis):** Eventos são persistidos no PostgreSQL de forma idempotente e depois publicados no Redis ZSET com TTL de 72h e limite de 1.000 eventos por cerveja. PostgreSQL é a fonte da verdade para polling; Redis é usado apenas como cache/fallback. Eventos duráveis são retidos por 90 dias e podados automaticamente.
- **Health Checks:** `/healthz` é liveness (sempre 200 se o processo está vivo). `/readyz` é readiness (valida DB + Redis com timeout de 1s).
- **Connection Pool:** `SetMaxOpenConns(10)`, `SetMaxIdleConns(5)`, `SetConnMaxLifetime(5m)` explicitamente configurados para evitar exaustão do PostgreSQL.
- **JWT Secret:** Panic no boot se `JWT_SECRET` não estiver definida. Em testes, use `TESTING=true` para bypass.
- **Firebase Cloud Messaging:** Nesta fase, a API apenas regista e remove tokens FCM autenticados. O envio de notificações e o Firebase Admin SDK ainda não estão configurados.

## API Endpoints

### Place Search

- `GET /api/v1/places/autocomplete?input={text}&sessionToken={uuid}` - Search up to five Google Places suggestions. `languageCode` and `regionCode` are optional; they default to `pt-BR` and `BR`.

Configure `GOOGLE_PLACES_API_KEY` on the backend after enabling Google Places API (New) and billing in Google Cloud. The key is sent only from the backend to Google and must never be embedded in the Flutter app. Requests are limited to 60 per client IP per minute.

### Beer Operations

- `GET /api/v1/beers` - List all beers
- `POST /api/v1/beers` - Create a new beer
- `GET /api/v1/beers/{id}` - Get beer details
- `PUT /api/v1/beers/{id}` - Update beer
- `DELETE /api/v1/beers/{id}` - Delete beer
- `GET /api/v1/beers/search` - Search beers with filters
- `GET /api/v1/beers/{id}/events` - List beer events (Redis + PostgreSQL fallback)
- `POST /api/v1/beers/{id}/comments` - Add comment
- `DELETE /api/v1/beers/{id}/comments/{commentId}` - Delete comment
- `POST /api/v1/beers/{id}/comments/{commentId}/like` - Like comment
- `POST /api/v1/beers/{id}/reports` - Report beer (moderation)
- `POST /api/v1/beers/{id}/deletion-requests` - Request beer deletion (moderation)
- `GET /api/v1/beers/{id}/reports` - Get beer reports (admin)
- `GET /api/v1/admin/reports` - Get all reports (admin)
- `PATCH /api/v1/admin/reports/{id}` - Resolve report (admin)
- `GET /api/v1/admin/deletion-requests` - Get deletion requests (admin)
- `PATCH /api/v1/admin/deletion-requests/{id}` - Resolve deletion request (admin)

### User Operations

- `POST /api/v1/users/register` - Register new user
- `POST /api/v1/users/login` - User login
- `POST /api/v1/users/oauth` - OAuth2/OIDC login (Google/Apple)
- `GET /api/v1/users/{id}` - Get user profile
- `PUT /api/v1/users/{id}` - Update profile
- `DELETE /api/v1/users/{id}` - Delete account
- `POST /api/v1/users/{id}/push/subscribe` - Subscribe to push
- `POST /api/v1/users/{id}/push/unsubscribe` - Unsubscribe from push
- `GET /api/v1/users/{id}/push` - List push subscriptions
- `POST /api/v1/users/{id}/push/fcm/register` - Register an authenticated user's FCM token
- `POST /api/v1/users/{id}/push/fcm/unregister` - Unregister an FCM token

### Authorization and Rate Limits

| Operation | Access |
| --- | --- |
| `GET /api/v1/beers`, `/beers/search`, `/beers/enums`, `/beers/{id}`, `/feed`, `/breweries`, `/breweries/{id}`, public stats, health, and docs | Public |
| `POST /api/v1/users/register`, `/users/login`, `/users/oauth`, `/auth/refresh` | Public; registration/login/OAuth are limited to 5 requests per IP per minute |
| `POST /api/v1/beers`, `/beers/{id}/comments`, `/beers/{id}/comments/{commentId}/like`, `/beers/{id}/reports`, `/beers/{id}/deletion-requests` | Authenticated; creator/reporter IDs come from the JWT, not request data |
| `PUT /api/v1/beers/{id}` | Beer creator or admin; creator is checked against the stored beer |
| `DELETE /api/v1/beers/{id}`, `DELETE /beers/{id}/comments/{commentId}`, `GET /beers/{id}/events`, `GET /beers/{id}/reports` | Admin |
| `GET/PATCH /api/v1/admin/reports[/{id}]`, `GET/PATCH /admin/deletion-requests[/{id}]`, `GET /admin/stats`, `POST/PUT /breweries[/{id}]` | Admin |
| `GET/PUT/DELETE /api/v1/users/{id}`, `/users/{id}/push/**` | Target user or admin; a non-admin's JWT subject must match `{id}` |
| `GET /api/v1/users/me/stats` | Authenticated; statistics are scoped to the JWT subject |

### Account Deletion Policy

Account deletion runs as one database transaction. Beer catalog entries and their
event history are retained with the deleted creator anonymized; the user's
comments are removed and their likes are removed from remaining comments.
Moderation records are retained for audit with the submitter/reviewer IDs and
free-text description/details cleared. Push subscriptions, FCM registrations,
and refresh tokens are deleted through account foreign-key cascades.

Every authenticated request verifies that the JWT subject still exists, so
access tokens stop working immediately after deletion. If the account store
cannot be checked, protected requests fail with `503` rather than trusting a
stale token.

All API write methods also share a 10-request-per-IP-per-minute limit. Beer reports
have an additional 5-request-per-authenticated-user-per-minute limit. The report
limit is enforced by one router-scoped limiter, not recreated per request.

### Monitoring

- `GET /healthz` - Liveness probe (always 200 if process alive)
- `GET /readyz` - Readiness probe (DB + Redis check, 503 if unavailable)
- `GET /api/v1/health` - Legacy health check (200 OK)
- `GET /api/v1/stats` - Public statistics (total beers + top styles)
- `GET /api/v1/admin/stats` - Admin statistics panel (requires admin role)
- `GET /api/v1/users/me/stats` - Authenticated user personal statistics
- `GET /metrics` - Prometheus metrics (non-serverless only)

## Testing

```bash
# Formatação (o CI quebra se não estiver gofmt)
gofmt -l $(go list -f '{{.Dir}}' ./...) && git diff --exit-code

# Trindade obrigatória de CI
go vet ./...
TESTING=true go test -race -cover ./...

# Auditoria de vulnerabilidades
govulncheck ./...

# Benchmark (serverless: alocações importam)
go test -bench=. -benchmem ./...
```

### Performance notes

- Fuzzy beer search uses the generated `name_desc_trgm` column so PostgreSQL
  can use its existing `gin_trgm_ops` index. Validate plans with
  `EXPLAIN (ANALYZE, BUFFERS)` against representative data before adding more
  indexes.
- Outbound Places and moderation calls reuse their `http.Client`. Go 1.27's
  `net/http` handles bounded draining of closed HTTP/1 response bodies; do not
  add custom drain goroutines.
- The search benchmarks in `internal/beer/usecase` use a mock repository.
  They measure Go-side work, not PostgreSQL latency or query plans. Use
  `http_request_duration_seconds` and the SQL pool wait metrics to identify
  production bottlenecks before changing pagination, stats queries, or pool
  limits.
- No `default.pgo` is committed and pprof endpoints are not exposed by the
  server. Evaluate PGO only with a representative CPU profile collected in a
  protected environment; do not use synthetic/mock benchmarks as a production
  profile. Go 1.27 provides goroutine-leak profiling, but this service does not
  expose pprof endpoints publicly.

## CI/CD

O projeto usa GitHub Actions com os seguintes jobs:

1. **vulncheck**: Executa `govulncheck ./...` como passo bloqueante.
2. **build-test**: Build, vet, fmt check e race detector tests.

Arquivo: `.github/workflows/ci.yml`

## Deployment

### Docker (container-based)

A aplicação é empacotada como imagem Docker distroless (`gcr.io/distroless/static-debian12`).

#### Build

```bash
docker build -t beer-evaluation-api .
```

#### Run

```bash
docker run -p 8082:8082 \
  -e DB_CONN_STRING="postgres://user:pass@host:5432/db?sslmode=require" \
  -e JWT_SECRET="your-secret" \
  beer-evaluation-api
```

#### Variáveis de ambiente

| Nome | Descrição |
| ------ | ----------- |
| `DB_CONN_STRING` | DSN completo do PostgreSQL (preferred) |
| `JWT_SECRET` | Secreto para assinar/validar JWT (obrigatório) |
| `DB_RESET_SCHEMA` | `true`/`false` para controlar reset do schema no arranque |
| `CORS_ALLOWED_ORIGINS` | Origens permitidas |
| `TRUST_PROXY` | `true` somente quando um proxy confiável sobrescreve `X-Forwarded-For` |
| `OPENAI_API_KEY` | API key para moderação de conteúdo (opcional) |
| `REDIS_URL` | URL do Redis para cache compartilhado de moderação (opcional) |

#### Observabilidade (Prometheus / Grafana / Tempo / Loki)

A aplicação expõe métricas no endpoint `/metrics` (formato Prometheus).

| Métrica | Tipo | Labels | Descrição |
| --------- | ------ | -------- | ----------- |
| `http_request_duration_seconds` | Histogram | `route`, `method`, `status` | Duração das requisições HTTP |
| `http_requests_total` | Counter | `route`, `method`, `status` | Total de requisições por rota |
| `db_retry_attempts_total` | Counter | `operation` | Tentativas de retry no banco (`exec`, `query`, `queryrow`, `begintx`, `ping`) |
| `moderation_requests_total` | Counter | `status` | Requisições de moderação (`allowed` / `denied`) |
| `moderation_cache_hits_total` | Counter | `backend` | Hits no cache (`redis` ou `memory`) |
| `sse_active_connections` | Gauge | — | Conexões SSE ativas |
| `go_sql_open_connections` | Gauge | — | Conexões abertas no pool |
| `go_sql_in_use_connections` | Gauge | — | Conexões em uso |
| `go_sql_idle_connections` | Gauge | — | Conexões idle |
| `go_sql_wait_count_total` | Counter | — | Requests que esperaram por conexão |
| `go_goroutines` | Gauge | — | Goroutines ativas (coletores nativos) |
| `process_cpu_seconds_total` | Counter | — | Tempo CPU do processo (coletores nativos) |

##### Stack local unificada

```bash
docker compose up -d --build
```

Acesse:

- **API:** <http://localhost:8080>
- **API / Métricas:** <http://localhost:8080/metrics>
- **Prometheus:** <http://localhost:9090>
- **Grafana:** <http://localhost:3000> (admin/admin)

##### Validação automatizada

O script `scripts/observability_load_test.sh` gera carga na API e valida métricas, traces e dashboard:

```bash
# Suba a API e a stack de observabilidade
BASE_URL=http://localhost:8080 ./scripts/observability_load_test.sh
```

Variáveis opcionais: `PROM_URL`, `TEMPO_URL`, `GRAFANA_URL`, `GRAFANA_USER`, `GRAFANA_PASSWORD`.

#### Deploy em produção

O `Dockerfile` produz uma imagem estática otimizada. Exemplos de plataformas:

- **Render:** `Dockerfile` como build method
- **Fly.io:** `fly launch` com o Dockerfile existente
- **AWS App Runner:** deploy direto do repositório

## License

This project is licensed under the MIT License - see the [LICENSE](LICENSE) file for details.
