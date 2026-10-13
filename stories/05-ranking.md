# 05 — Ranking de negócios baseado em reviews

## Meta

| Campo | Valor |
|-------|-------|
| ID | `STORY-05` |
| Prioridade | P1 |
| Dependências | [03](03-business-service.md), [04](04-review-service.md) |
| Agente sugerido | `backend-review` / `data` |
| Repos/artefatos | lógica no review service + colunas em `businesses` |

## User story

Como **usuário buscando negócios**, quero **ver resultados ordenados por qualidade das reviews**, para **encontrar estabelecimentos melhores primeiro**.

## Contexto técnico

Ranking materializado nas colunas `avg_rating`, `review_count` e `ranking_score` da tabela `businesses`. Atualizado quando reviews mudam. Fórmula simples e previsível no MVP; o Elasticsearch (story 06) usa esses campos no `_score` / sort.

## Tasks

1. **Definir fórmula de `ranking_score`**  
   - Abordagem de mercado (Bizfinder-like simplificado): média bayesiana  
     `score = (C * m + sum_ratings) / (C + review_count)`  
     onde `m` = média global, `C` = confiança (ex.: 10).  
   - Persistir também `avg_rating` e `review_count` crus.

2. **Atualização síncrona no write path**  
   - No review service, após commit da review: recalcular agregados do `business_id` e `UPDATE businesses`.  
   - Tecnologia: transação única (insert review + update business) com `SELECT AVG/COUNT` ou maintenance via SQL.

3. **Endpoint/ordenação no business service**  
   - `GET /businesses?sort=ranking` (default após ranking existir).

4. **Job de reconciliação (opcional mas recomendado)**  
   - Cron/worker Go ou `pg_cron` que recalcula todos os scores periodicamente para corrigir drift.

5. **Testes**  
   - Fixtures: negócio com poucas reviews vs muitas; score bayesiano não eleva outlier único acima de negócio estável.

## Critérios de aceite

- [ ] Criar review atualiza `avg_rating`, `review_count`, `ranking_score` do business.
- [ ] Listagem ordenada por `ranking_score` DESC funciona.
- [ ] Fórmula documentada no README do serviço.
- [ ] Teste cobre update de agregados.

## Definition of Done

Agregados consistentes após writes de review; business list consome o ranking; campos prontos para indexação no ES (story 06).
