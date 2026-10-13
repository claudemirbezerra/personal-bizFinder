# 01 — Ambiente Docker local

## Meta

| Campo | Valor |
|-------|-------|
| ID | `STORY-01` |
| Prioridade | P0 — bloqueia tudo |
| Dependências | — |
| Agente sugerido | `infra` |
| Repos/artefatos | `docker-compose.yml`, `.env.example`, pasta `infra/docker/` (opcional) |

## User story

Como **desenvolvedor**, quero **subir Postgres, Redis e Elasticsearch (e depois Kafka/Debezium) com um único comando**, para **reproduzir localmente o mesmo stack que o deploy usará**.

## Contexto técnico

O sistema Bizfinder-like depende de vários data stores. Antes de serviços e CI/CD, o ambiente local deve espelhar o essencial da produção via Docker Compose. Começamos com Postgres, Redis e Elasticsearch; Kafka + Debezium entram quando a story de CDC estiver ativa, mas o Compose já deve reservar serviço/placeholder documentado.

## Tasks

1. **Criar `docker-compose.yml` na raiz (ou `infra/`)**  
   - Abordagem: Docker Compose v2 com networks nomeadas e volumes persistentes.  
   - Tecnologia: imagens oficiais `postgres:16`, `redis:7-alpine`, `docker.elastic.co/elasticsearch/elasticsearch:8.x` (single-node, `xpack.security.enabled=false` só em local).

2. **Expor portas e healthchecks**  
   - Postgres `5432`, Redis `6379`, ES `9200`.  
   - Healthcheck nativo (`pg_isready`, `redis-cli ping`, curl no `_cluster/health`) para services dependerem de `condition: service_healthy`.

3. **Arquivo `.env.example`**  
   - Credenciais locais (`POSTGRES_USER`, `POSTGRES_PASSWORD`, `POSTGRES_DB`, etc.) sem secrets reais no git.

4. **Documentar `docker compose up -d` no README do projeto**  
   - Comando único + como verificar cada serviço.

5. **Preparar stub para Kafka + Debezium (comentado ou profile Compose)**  
   - Abordagem: `profiles: [cdc]` com `bitnami/kafka` (ou Redpanda) + Debezium Connect, ativado só na story 06.  
   - Evita poluir o boot diário até o CDC ser necessário.

6. **Reservar profile `obs` (documentado; implementação na story 12)**  
   - Placeholder no Compose/README: Prometheus, Grafana, OTel Collector, Jaeger — detalhes em [12-observability](12-observability.md).

7. **Garantir que apps futuros usem hostnames Compose**  
   - Convenção: `postgres`, `redis`, `elasticsearch` como service names na rede interna.

## Critérios de aceite

- [ ok ] `docker compose up -d` sobe Postgres, Redis e Elasticsearch sem erro.
- [ ok ] Healthchecks passam; volumes persistem dados após restart.
- [ ok ] `.env.example` documenta variáveis obrigatórias.
- [ standby ] Profile/stub CDC documentado (mesmo que desligado por padrão).
- [ standby ] Profile `obs` referenciado (implementação completa na story 12).

## Definition of Done

Compose versionado, documentado e validado em máquina local Windows/Linux; pronto para migrations (story 02) e serviços Go conectarem via env.
