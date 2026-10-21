# 10 — Minikube + Kubernetes (simular EKS local)

## Meta

| Campo | Valor |
|-------|-------|
| ID | `STORY-10` |
| Prioridade | P1 (aprendizado de K8s / EKS-like) |
| Dependências | [09](09-cicd-github-actions.md) com imagem no registry (GHCR) |
| Agente sugerido | `devops` |
| Repos/artefatos | `infra/k8s/` ou Helm charts; docs de minikube |

## User story

Como **desenvolvedor aprendendo Kubernetes no estilo EKS**, quero **rodar o stack no minikube com os mesmos padrões de Deployments, Services, Ingress e Jobs de migration**, para **praticar o modelo de deploy em cluster sem custo de AWS**.

## Contexto técnico

MVP de estudo: **minikube** (gratuito, local) em vez de EKS + Terraform na AWS. O aprendizado alvo é o mesmo do EKS: workloads Kubernetes, Helm, probes, Secrets/ConfigMaps, Ingress e migrations como Job no cluster. Dados (Postgres, Redis, ES) sobem **no cluster** (Deployments/StatefulSets + PVC) para espelhar “tudo no K8s”; Compose continua sendo o caminho rápido de desenvolvimento (story 01).

**Fora de escopo nesta story:** VPC, EKS managed, RDS, ElastiCache, ECR, Terraform AWS. Esses ficam como **evolução futura** (quando houver orçamento/vontade de cloud real); os charts Helm desta story devem ser reutilizáveis depois só trocando values (image registry, Ingress class, storage class).

## Tasks

1. **Pré-requisitos e cluster local**  
   - Documentar instalação: Docker Desktop (ou driver preferido) + **minikube** + `kubectl` + **Helm 3**.  
   - `minikube start` com recursos mínimos documentados (ex.: 4 CPU / 6–8 GB se Kong + Keycloak + ES no mesmo cluster).  
   - Addons: **ingress** (nginx), **metrics-server** (opcional).  
   - Namespace `bizfinder` (ou `dev`).

2. **Dados no cluster (fase MVP)**  
   - **Postgres 16** (Deployment ou StatefulSet + PVC); Secret com user/password/db.  
   - Database da aplicação criado no bootstrap (task 4); schemas/extensões continuam nas migrations.  
   - **Redis** no cluster (Deployment + Service).  
   - **Elasticsearch** no cluster (StatefulSet + PVC) quando a story 06 estiver no caminho; senão documentar como opcional / profile.  
   - Kafka/Debezium: opcional no minikube (pesado); pode ficar só no Compose profile `cdc` no MVP — documentar a diferença.

3. **Imagens da aplicação**  
   - Consumir imagens da story 09 no **GHCR** (`business`, `review`, `migrate`) com tag SHA.  
   - Alternativa offline: `minikube image load` / build com `eval $(minikube docker-env)` documentada no README.  
   - Kong e Keycloak: imagens oficiais; config do Kong e realm em ConfigMap (mesma ideia da story 08). Keycloak usa database `keycloak` na mesma instância Postgres, fora dos schemas `business` e `review`.

4. **Bootstrap do banco e migrations**  
   - Migrations rodam **dentro do cluster** (mesmo padrão que se usaria no EKS com RDS privado).  
   - **Imagem `migrate`**: a da story 09 (`FROM migrate/migrate` + migrations).  
   - **Job de bootstrap** (Helm hook `pre-install,pre-upgrade`, `hook-weight: -10`): cria o database/usuário do Keycloak se não existirem. Idempotente.  
   - **Job de migration** (hook `hook-weight: -5`): `migrate ... up`, `backoffLimit: 1`, `hook-delete-policy: before-hook-creation,hook-succeeded`.  
   - Secret com `DATABASE_URL` e senha do Keycloak criado antes dos Jobs (manifesto ou hook com weight menor).  
   - Se o Job falhar, `helm upgrade` falha e os Deployments não trocam de imagem. Version dirty: mesmo `force` do README via `kubectl run` com a imagem `migrate`.  
   - Não usar initContainer nos serviços para migrar (réplicas disputariam).  
   - **Seed `000004`**: ok em `dev` local.  
   - **Readiness**: Deployments com `readinessProbe` em `/ready` (story 12); enquanto não existir, `/health`.

5. **Manifests / Helm**  
   - Preferência: **Helm** charts mínimos parametrizando `image.repository` e `image.tag`.  
   - Deployments + Services para business, review, Kong, Keycloak (+ dados da task 2).  
   - **Ingress** (addon nginx do minikube) expondo o Kong (e opcionalmente Keycloak admin em path/host separado).  
   - ConfigMaps/Secrets: `DATABASE_URL`, admin Keycloak, URLs internas. Sem `JWT_SECRET` de serviço Go.

6. **Integração com a esteira (sem AWS)**  
   - CI (story 09) só **builda e publica no GHCR**.  
   - Deploy no minikube é **local** (máquina do desenvolvedor): `helm upgrade --install` com a tag SHA (ou `latest` em dev). Documentar `make k8s/deploy TAG=<sha>`.  
   - Opcional (nice-to-have): job de Actions com **kind** só para smoke de `helm template` / dry-run — não obrigatório no MVP.  
   - Não exigir OIDC GitHub→AWS nem `aws eks update-kubeconfig`.

7. **Espelho Compose ↔ minikube**  
   - Documentar paridade: Compose = feedback rápido; minikube = mesmo modelo de workload que EKS.  
   - O que pode ficar só no Compose no MVP (ex.: Kafka/Debezium) vs o que sobe no cluster.

8. **Runbook**  
   - `minikube start`, addons, `helm upgrade`, `minikube tunnel` / URL do Ingress, logs dos Jobs de bootstrap/migration, `minikube delete`.  
   - Nota curta de evolução: “quando for para cloud de verdade: mesmos charts + Terraform (VPC/EKS/RDS) + ECR/OIDC”.

## Critérios de aceite

- [ ] `minikube start` + addons documentados e reproduzíveis.
- [ ] Primeiro `helm upgrade --install` num Postgres vazio cria o database `keycloak`, aplica migrations e só então sobe os serviços.
- [ ] Deploy com migration quebrada falha no Job e mantém a versão anterior dos serviços.
- [ ] Gateway acessível via Ingress do minikube.
- [ ] Imagens puxadas do GHCR (ou carregadas via `minikube image load`) com tag documentada.
- [ ] README de `infra/k8s` (ou charts) completo; sem dependência de conta AWS.

## Definition of Done

Stack Bizfinder rodando no minikube com padrões EKS-like (Helm, Ingress, Jobs de migration, probes); pipeline da story 09 alimenta as imagens; caminho para EKS/Terraform fica só como evolução documentada, não como entrega desta story.
