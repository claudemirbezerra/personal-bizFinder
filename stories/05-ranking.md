# 05 — Ranking de negócios baseado em reviews

## Meta

| Campo | Valor |
|-------|-------|
| ID | `STORY-05` |
| Prioridade | P1 |
| Dependências | [03](03-business-service.md), [04](04-review-service.md) |
| Agente sugerido | `backend-review` / `data` |
| Repos/artefatos | lógica no review service + colunas em `businesses` |
| Spec | [`specs/002-business-ranking/`](../specs/002-business-ranking/) |

## User story

Como **usuário buscando negócios**, quero **ver resultados ordenados por qualidade das reviews**, para **encontrar estabelecimentos melhores primeiro**.

## Contexto técnico

Ranking materializado nas colunas `avg_rating`, `review_count` e `ranking_score` da tabela `businesses`. Atualizado quando reviews mudam. Fórmula simples e previsível no MVP; o Elasticsearch (story 06) usa esses campos no `_score` / sort.

## Tasks

1. **Definir fórmula de `ranking_score`**  
   - Abordagem de mercado (Bizfinder-like simplificado): média bayesiana  
     `score = (C * m + sum_ratings) / (C + review_count)`  
     onde `m` = média global (fallback `3.5`), `C = 10`.  
   - Persistir também `avg_rating` e `review_count` crus.  
   - ✅ Documentado em `review-bizfinder/README.md`.

2. **Atualização síncrona no write path**  
   - No review service, **antes do commit** da review: recalcular agregados do `business_id` e `UPDATE business.businesses` na mesma transação.  
   - ✅ `ranking.RefreshBusiness` via `ReviewChangedHook` in-tx.

3. **Endpoint/ordenação no business service**  
   - ✅ `GET /businesses` default `ranking_score DESC, id ASC`; `?sort=name` alfabético; `sort` inválido → 400.

4. **Job de reconciliação (opcional mas recomendado)**  
   - ✅ On-demand: `make reconcile/ranking` / `go run main.go reconcile-ranking` (Cobra no review service). Sem cron/Compose schedule no MVP.

5. **Testes**  
   - ✅ Fixtures unit + integration: muitas reviews sólidas vs um outlier; create atualiza agregados; list ordena por ranking; reconcile repara drift.

## Critérios de aceite

- [x] Criar review atualiza `avg_rating`, `review_count`, `ranking_score` do business.
- [x] Listagem ordenada por `ranking_score` DESC funciona.
- [x] Fórmula documentada no README do serviço.
- [x] Teste cobre update de agregados.

## Definition of Done

Agregados consistentes após writes de review; business list consome o ranking; campos prontos para indexação no ES (story 06). Sem ES/CDC/gateway nesta story.
