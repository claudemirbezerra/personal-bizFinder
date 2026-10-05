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
   - **ECR** repositories para business e review. Kong e Keycloak usam a imagem oficial; a config do Kong e o realm vão em ConfigMap. Keycloak tem volume ou banco próprio, fora dos schemas `business` e `review`.  
   - IAM IRSA para pods puxarem secrets/params se necessário.

3. **Dados (fase MVP)**  
   - **RDS Postgres** (instância pequena) **ou** Postgres no cluster para baratear aprendizado — escolha fixada: **RDS free-tier-ish / db.t4g.micro** em `dev` para aproximar produção.  
   - **ElastiCache Redis** opcional na mesma story se custo ok; senão Redis no cluster documentado como atalho.

4. **Manifests Kubernetes**  
   - Deployments + Services + Ingress (AWS Load Balancer Controller).  
   - ConfigMaps/Secrets para `DATABASE_URL`, admin do Keycloak, URLs internas. Sem `JWT_SECRET` de serviço Go.  
   - Tecnologia: manifests plain YAML ou **Helm** charts mínimos — preferência: Helm para parametrizar `image.tag`.

5. **Integração com GitHub Actions**  
   - Job `deploy` em `main`: `aws eks update-kubeconfig` + `helm upgrade --install` com tag do SHA.  
   - Tecnologia: OIDC GitHub → AWS (sem access keys de longo prazo) — padrão de mercado.

6. **Espelho do Compose**  
   - Documentar paridade: o que é managed na AWS vs container local (Kafka/Debezium/ES podem ficar só locais no MVP cloud).

7. **Destroy/runbook**  
   - Como `terraform destroy` com segurança; custos estimados.

## Critérios de aceite

- [ ] `terraform apply` sobe VPC + EKS + ECR (e RDS se no escopo).
- [ ] Gateway (ou business) acessível via Ingress/Load Balancer.
- [ ] Actions faz deploy da nova imagem após push em `main`.
- [ ] State remoto configurado; README de infra completo.

## Definition of Done

Infra como código aplicável em conta AWS de estudo; app mínimo no ar; pipeline build→push→deploy fechado.
