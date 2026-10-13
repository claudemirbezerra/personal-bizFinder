# 03 — Business service (Go)

## Meta

| Campo | Valor |
|-------|-------|
| ID | `STORY-03` |
| Prioridade | P0 |
| Dependências | [01](01-local-docker.md), [02](02-database-schema.md) |
| Agente sugerido | `backend-business` |
| Repos/artefatos | `services/business/` (módulo Go próprio) |

## User story

Como **usuário autenticado do produto**, quero **listar e detalhar negócios (e criar/atualizar no MVP admin/seed)**, para **descobrir estabelecimentos antes da busca avançada com Elasticsearch**.

## Contexto técnico

Primeiro serviço de domínio. Expõe HTTP REST em Go, lê/escreve tabelas de `business` no Postgres compartilhado. A listagem inicial pode filtrar por termo/categoria/cidade via SQL; depois a story 06 move a busca pesada para o ES. Este serviço entrega o **primeiro endpoint “verde”** que desbloqueia CI/CD (story 09).

## Tasks

1. **Scaffold do módulo Go**  
   - Layout: `cmd/server`, `internal/domain/handler.go`, `internal/domain/service.go`, `internal/domain/service_test.go`,  `internal/domain/repository.go`, ...  
   - Tecnologia: Go 1.22+, módulo `github.com/.../business-bizfinder`.

2. **HTTP framework**  
   - Tecnologia: **chi** ou **echo** (leve, idiomático). Preferência deste backlog: **chi** + `net/http` stdlib.

3. **Endpoints MVP**  
   - `GET /health`  
   - `GET /businesses` — query params: `q`, `category`, `location` (city/state)  
   - `GET /businesses/{id}`  
   - `POST /businesses` (JWT no Kong e `X-User-Id` no service ficam na [story 13](13-auth-on-writes.md); até lá, interno/dev)

4. **Acesso a dados**  
   - Tecnologia: **pgx** + SQL explícito (ou sqlc). Evitar ORM pesado no MVP.

5. **Config via env**  
   - `DATABASE_URL`, `HTTP_PORT`, `LOG_LEVEL`. Biblioteca: `caarlos0/env` ou std `os.Getenv`.

6. **Dockerfile multi-stage**  
   - Build `golang:1.22` → runtime `distroless` ou `alpine` mínimo — necessário para story 09.

7. **Testes**  
   - Unitários no service; teste de integração do repository com Postgres de teste (testcontainers-go ou Compose no CI).

8. **Contrato JSON estável**  
   - Documentar campos (`id`, `name`, `category`, `location`, `avg_rating`, `review_count`, `ranking_score`) para gateway e front.

9. **Adicionar swagger para endpoints**
   - Inicialmente checar se o Swaggo atende o que precisamos e aplicar.

## Critérios de aceite

- [ ] `GET /health` e `GET /businesses` funcionam contra o Postgres local.
- [ ] Filtros básicos `q` / `category` / `location` retornam dados coerentes.
- [ ] Dockerfile builda imagem localmente.
- [ ] Testes automatizados passam (`go test ./...`).

## Definition of Done

Service rodando via Compose (ou binário local) + imagem Docker; endpoint health pronto para pipeline (story 09).
