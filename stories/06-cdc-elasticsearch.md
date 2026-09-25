# 06 — CDC Postgres → Elasticsearch (busca)

## Meta

| Campo | Valor |
|-------|-------|
| ID | `STORY-06` |
| Prioridade | P1 |
| Dependências | [01](01-local-docker.md), [02](02-database-schema.md), [03](03-business-service.md), [05](05-ranking.md) |
| Agente sugerido | `data` |
| Repos/artefatos | Compose profile `cdc`, index template ES, query no business service |

## User story

Como **usuário**, quero **buscar negócios por termo, localização e categoria de forma rápida**, para **encontrar resultados relevantes sem varrer o Postgres a cada request**.

## Contexto técnico

Fonte da verdade continua no Postgres. Elasticsearch é índice de leitura atualizado por **CDC** (Change Data Capture). Pipeline de mercado: **Debezium** captura WAL do Postgres → **Kafka** → sink/connector ou consumer que indexa documentos em ES. A API de busca no business service passa a consultar o ES.

## Tasks

1. **Ativar profile Compose `cdc`**  
   - Kafka (ou **Redpanda** para setup mais leve) + **Debezium Kafka Connect**.  
   - Habilitar `wal_level=logical` no Postgres do Compose.

2. **Connector Debezium Postgres**  
   - Publicar mudanças de `business.businesses` (e campos de ranking).  
   - Tecnologia: Debezium official connector JSON.

3. **Index Elasticsearch `businesses`**  
   - Mapping: `name` (text + keyword), `description` (text), `category` (keyword), `city`/`state` (keyword), `location` geo_point opcional, `ranking_score` (float), `avg_rating`, `review_count`.

4. **Consumer/sink para ES**  
   - Opção fixada: **Elasticsearch Sink Connector** (Kafka Connect) ou consumer Go mínimo se sink for complexo no local. Preferência: sink connector no Connect cluster.

5. **API de busca no business service**  
   - `GET /businesses/search?q=&category=&location=` → cliente oficial **olivere/elastic** v7 ou **go-elasticsearch** (Elastic oficial).  
   - Query: `multi_match` em name/description + filters term em category/location + sort `ranking_score`.

6. **Fallback**  
   - Se ES indisponível, degradar para SQL da story 03 (circuit breaker simples) — documentar comportamento.

7. **Documentar runbook**  
   - Como reindexar do zero (snapshot SQL → bulk ES) se o tópico atrasar.

## Critérios de aceite

- [ ] Insert/update de business no Postgres aparece no ES em poucos segundos.
- [ ] Busca por termo, categoria e localização retorna hits coerentes.
- [ ] Resultados respeitam ordenação por `ranking_score`.
- [ ] Profile `cdc` documentado no Compose.

## Definition of Done

Pipeline CDC rodando em local; endpoint de search usando ES; mapeamento e runbook versionados.
