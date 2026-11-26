# 09 — CI/CD com GitHub Actions

## Meta

| Campo | Valor |
|-------|-------|
| ID | `STORY-09` |
| Prioridade | P0 (iniciar cedo) |
| Dependências | [03](03-business-service.md) com `/health` + Dockerfile; expandir para demais services |
| Agente sugerido | `devops` |
| Repos/artefatos | `.github/workflows/`, Dockerfiles por serviço |

## User story

Como **desenvolvedor**, quero **uma esteira que testa, builda e publica imagens a cada push**, para **aprender CI/CD de mercado e preparar o deploy no minikube (story 10)**.

## Contexto técnico

Começar **assim que o business service tiver o primeiro endpoint**. Padrão de mercado: lint/test → build Docker → push para **GHCR**. Deploy no cluster (minikube, padrões EKS-like) fica na story 10; aqui a esteira já produz artefato versionado (`git sha` tag).

**Registry:** GHCR é o alvo do MVP (sem conta AWS / ECR). Um workflow ECR legado no repo, se existir, fica fora do escopo desta story até uma eventual fase cloud.

## Tasks

1. **Workflow `business-ci.yml` (primeiro)**  
   - Triggers: `pull_request` em paths `business-bizfinder/**` e `infra/migrate/**` (os testes de integração aplicam essas migrations); `push` em `main` sem filtro de path (task 4).  
   - Jobs: `test` (`go test ./...`) → `integration` (`make test/integration`: Postgres descartável via Docker do runner + todas as migrations de `infra/migrate`) → `docker-build` (e push só em `main`).  
   - O job `integration` é o que pega migration quebrada antes do merge; sem ele, a falha só aparece no Job de migration da story 10.

2. **Actions de mercado**  
   - `actions/checkout`, `actions/setup-go`, `docker/setup-buildx-action`, `docker/login-action`, `docker/build-push-action`.  
   - Cache de módulos Go (`actions/cache` ou setup-go cache).

3. **Registry**  
   - Push para **GHCR** (`ghcr.io/<org>/business`, etc.) com `GITHUB_TOKEN` / `packages: write`.  
   - Não bloquear a story em ECR ou credenciais AWS.

4. **Replicar workflow** para `review` quando existir (matrix ou workflows separados por path filter, com a pasta do review + `infra/migrate/**` no PR). Kong e Keycloak não entram nessa esteira: imagens oficiais + `infra/kong/kong.yml` e `infra/keycloak/bizfinder-realm.json`.  
   - Imagem `migrate` (`infra/migrate/Dockerfile`: `FROM migrate/migrate` + `COPY migrations /migrations`). PR em `infra/migrate/**` só builda, sem push.  
   - **Regra de tag**: todo push em `main` builda e publica **todas** as imagens (business, review, `migrate`) com a tag do SHA, mesmo as que não mudaram. A story 10 faz `helm upgrade` com um único SHA para todas; com filtro de path em `main`, um commit só no business deixaria `review:<sha>` e `migrate:<sha>` inexistentes e o deploy quebraria com "image not found". Filtro de path vale só para `pull_request`.

5. **Quality gates**  
   - Falha de teste bloqueia push de imagem.  
   - Opcional: `golangci-lint` action.

6. **Secrets documentados**  
   - `GITHUB_TOKEN` (padrão do Actions) para GHCR.  
   - Nunca commitar credenciais.

7. **Badge / status no README**  
   - Link do workflow no README raiz ou de `stories/`.

## Critérios de aceite

- [ ] PR no business service roda testes unitários e de integração no Actions.
- [ ] PR que altera só `infra/migrate/**` roda os testes de integração e falha se uma migration quebrar.
- [ ] Merge em `main` publica business, review (quando existir) e `migrate`, todas com o mesmo SHA no GHCR.
- [ ] Workflow falha se testes falharem.
- [ ] Documentação de secrets e como rodar localmente o mesmo Dockerfile.

## Nota de implementação (2026-11-26)

Os workflows vivos disparam só em `workflow_dispatch`. Não há `pull_request` nem `push`. Um dispatch manual em `refs/heads/main` publica no GHCR com `GITHUB_TOKEN`: Business CI publica `business` e `migrate`, Review CI publica `review`. Os critérios acima que falam de pull request e de merge em `main` continuam sendo o texto original da story; o YAML atual não faz isso. A prova sem conta paga é `make docker/registry-up`, `make docker/publish-local` e `make docker/registry-down`. `publish-ecr.yml` segue manual e fora do gate. A spec em `specs/006-cicd-github-actions/` permanece a fonte da especificação.

## Definition of Done

Esteira verde no business service; template reutilizável para os outros serviços; artefato no GHCR pronto para o minikube (story 10).

## Nota de timing

Não esperar o sistema completo: abrir esta story em paralelo logo após o primeiro `GET /health` da story 03.
