# 10 — Terraform + AWS (EKS) para deploy

## Meta

| Campo | Valor |
|-------|-------|
| ID | `STORY-10` |
| Prioridade | P1 (aprendizado de infra) |
| Dependências | [09](09-cicd-github-actions.md) com imagem no registry |
| Agente sugerido | `devops` |
| Repos/artefatos | `infra/terraform/`, manifests K8s ou Helm charts |

## User story

Como **desenvolvedor aprendendo cloud**, quero **provisionar a infra AWS com Terraform e rodar os serviços em Kubernetes**, para **deployar o mesmo stack que rodo em Docker local**.

## Contexto técnico

Projeto Terraform separado (ou pasta `infra/terraform`) versionado e integrado à esteira de publicação. Escopo de aprendizado focado: VPC, EKS, e consumo das imagens ECR. Dados gerenciados: RDS Postgres e ElastiCache Redis quando o orçamento/complexidade permitir; ES pode começar como serviço no cluster (StatefulSet) ou OpenSearch gerenciado numa fase 2.

## Tasks

1. **Repo/pasta Terraform**  
   - Backend de state: S3 + DynamoDB lock (padrão AWS).  
   - Ambientes: `dev` (único no MVP).

2. **Módulos essenciais**  
   - VPC (subnets públicas/privadas, NAT).  
   - **EKS** (módulo oficial `terraform-aws-modules/eks/aws`).  
   - **ECR** repositories para business, review e `migrate` (task 4). Kong e Keycloak usam a imagem oficial; a config do Kong e o realm vão em ConfigMap. Keycloak usa o database `keycloak` na mesma instância RDS (task 4), fora dos schemas `business` e `review`.  
   - IAM IRSA para pods puxarem secrets/params se necessário.

3. **Dados (fase MVP)**  
   - **RDS Postgres** (instância pequena) **ou** Postgres no cluster para baratear aprendizado — escolha fixada: **RDS free-tier-ish / db.t4g.micro** em `dev` para aproximar produção.  
   - `db_name` do RDS cria o database da aplicação (equivalente ao `POSTGRES_DB` do Compose). Schemas `auth`/`business`/`review` e extensões `citext`/`pg_trgm` continuam sendo criados pelas migrations; o usuário master do RDS tem permissão para esses `CREATE EXTENSION`.  
   - RDS em subnet privada, security group aceitando 5432 só dos nodes do EKS. Credencial master no Secrets Manager (`manage_master_user_password`) e espelhada no Secret do K8s.  
   - **ElastiCache Redis** opcional na mesma story se custo ok; senão Redis no cluster documentado como atalho.

4. **Bootstrap do banco e migrations**  
   - O runner do GitHub Actions não alcança o RDS privado, então `make migrate-up` não serve aqui. As migrations rodam dentro do cluster.  
   - **Imagem `migrate`**: `FROM migrate/migrate` + `COPY infra/migrate/migrations /migrations`. Buildada e publicada no ECR pela esteira da story 09, com a mesma tag SHA dos serviços.  
   - **Job de bootstrap** (hook Helm `pre-install,pre-upgrade`, `hook-weight: -10`): imagem `postgres:16` com `psql`, cria o database e o usuário do Keycloak se não existirem (`SELECT 'CREATE DATABASE keycloak' WHERE NOT EXISTS (...) \gexec`). Idempotente.  
   - **Job de migration** (hook Helm `pre-install,pre-upgrade`, `hook-weight: -5`): `migrate -path /migrations -database $DATABASE_URL up`, com o `DATABASE_URL` sem `search_path` (igual ao local). `backoffLimit: 1`, `hook-delete-policy: before-hook-creation,hook-succeeded`.  
   - Hooks `pre-install` rodam antes dos recursos comuns do chart. O Secret com `DATABASE_URL` e a senha do Keycloak precisa existir antes: criado pelo Terraform (provider `kubernetes`) ou declarado como hook com `hook-weight` menor que os Jobs.  
   - Se algum Job falhar, o `helm upgrade` falha e os Deployments não trocam de imagem. Version dirty se resolve com o mesmo `force` do README, via `kubectl run` com a imagem `migrate`.  
   - Não usar initContainer nos serviços: business e review compartilham as migrations e cada réplica tentaria migrar.  
   - **Seed `000004`**: roda em `dev` junto com as demais. Depois da story 08 ela só insere negócios; os usuários de smoke vêm do realm importado. Ambiente com dados reais exige tirar o seed das migrations versionadas.  
   - **Readiness**: Deployments com `readinessProbe` no `/ready` (story 12) para não receber tráfego sem banco. Enquanto o `/ready` não existir, usar `/health`.

5. **Manifests Kubernetes**  
   - Deployments + Services + Ingress (AWS Load Balancer Controller).  
   - ConfigMaps/Secrets para `DATABASE_URL`, admin do Keycloak, URLs internas. Sem `JWT_SECRET` de serviço Go.  
   - Tecnologia: manifests plain YAML ou **Helm** charts mínimos — preferência: Helm para parametrizar `image.tag`.

6. **Integração com GitHub Actions**  
   - Job `deploy` em `main`: `aws eks update-kubeconfig` + `helm upgrade --install` com tag do SHA. A mesma tag vale para a imagem `migrate`, então o upgrade aplica as migrations do commit antes de trocar os serviços.  
   - Tecnologia: OIDC GitHub → AWS (sem access keys de longo prazo) — padrão de mercado.

7. **Espelho do Compose**  
   - Documentar paridade: o que é managed na AWS vs container local (Kafka/Debezium/ES podem ficar só locais no MVP cloud).  
   - Local: `make deps/up` (Compose + `migrate-up`). AWS: Terraform (RDS + database) + Jobs de hook do Helm (bootstrap + migrations).

8. **Destroy/runbook**  
   - Como `terraform destroy` com segurança; custos estimados.  
   - Como inspecionar logs dos Jobs de bootstrap/migration e resolver version dirty.

## Critérios de aceite

- [ ] `terraform apply` sobe VPC + EKS + ECR (e RDS se no escopo).
- [ ] Primeiro `helm upgrade --install` num RDS vazio cria o database `keycloak`, aplica todas as migrations e só então sobe os serviços.
- [ ] Deploy com migration quebrada falha no Job e mantém a versão anterior dos serviços no ar.
- [ ] Gateway (ou business) acessível via Ingress/Load Balancer.
- [ ] Actions faz deploy da nova imagem após push em `main`.
- [ ] State remoto configurado; README de infra completo.

## Definition of Done

Infra como código aplicável em conta AWS de estudo; banco criado e migrado pelo próprio deploy; app mínimo no ar; pipeline build→push→deploy fechado.
