# 07 — Cache Redis na busca

## Meta

| Campo | Valor |
|-------|-------|
| ID | `STORY-07` |
| Prioridade | P1 |
| Dependências | [06](06-cdc-elasticsearch.md) (busca ES), Redis da [01](01-local-docker.md) |
| Agente sugerido | `backend-business` |
| Papel | `Um arquiteto de software sênior, especializado em contruir sistemas distribuídos com alta disponibílidade, grande conhecimento em clean arch e golang` | 
| Repos/artefatos | camada cache no business service |

## User story

Como **usuário**, quero **que buscas frequentes respondam rápido**, para **não sofrer latência repetida nas mesmas consultas populares**.

## Contexto técnico

Redis na frente das queries de search (e opcionalmente `GET /businesses/{id}`). Cache-aside: miss → ES → set com TTL. Invalidação por TTL curta no MVP; evolução: invalidar por key pattern quando CDC sinalizar mudança do business.

## Tasks

1. **Cliente Redis no business service**  
   - Tecnologia: **go-redis/redis** v9.

2. **Estratégia cache-aside na search**  
   - Key: `search:{hash(q,category,location,sort,page)}`.  
   - Value: JSON da response.  
   - TTL: 60–300s (fixar 120s no MVP).

3. **Cache de detalhe (opcional na mesma story)**  
   - Key: `business:{id}` TTL 5m.

4. **Métricas básicas**  
   - Logs ou contadores hit/miss (Prometheus mais tarde); no mínimo log estruturado.

5. **Invalidação mínima**  
   - Em update de business (se houver write path), `DEL business:{id}` e aceitar stale de search até TTL.  
   - Documentar que invalidação fine-grained de search fica para pós-MVP.

6. **Testes**  
   - Com Redis miniredis ou container: segundo request não chama ES (mock).

## Critérios de aceite

- [ ] Segunda busca idêntica é servida do Redis (hit).
- [ ] TTL expira e recarrega do ES.
- [ ] Indisponibilidade do Redis não derruba a API (fail-open para ES).

## Definition of Done

Cache ligado no caminho de busca; comportamento fail-open documentado; testes de hit/miss.
