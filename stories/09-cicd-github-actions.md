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

Como **desenvolvedor**, quero **uma esteira que testa, builda e publica imagens a cada push**, para **aprender CI/CD de mercado e preparar deploy na AWS**.

## Contexto técnico

Começar **assim que o business service tiver o primeiro endpoint**. Padrão de mercado: lint/test → build Docker → push para **Amazon ECR** (ou GHCR no início). Deploy em EKS fica completo com a story 10; aqui a esteira já produz artefato versionado (`git sha` tag).

## Tasks

1. **Workflow `business-ci.yml` (primeiro)**  
   - Triggers: `push`/`pull_request` em paths `services/business/**`.  
   - Jobs: `test` (`go test ./...`) → `docker-build` (e push só em `main`).

2. **Actions de mercado**  
   - `actions/checkout`, `actions/setup-go`, `docker/setup-buildx-action`, `docker/login-action`, `docker/build-push-action`.  
   - Cache de módulos Go (`actions/cache` ou setup-go cache).

3. **Registry**  
   - MVP de aprendizado: push para **GHCR** (`ghcr.io/<org>/business`) sem AWS;  
   - Em seguida (ou na mesma story se credenciais existirem): **ECR** com `aws-actions/amazon-ecr-login`.

4. **Replicar workflow** para `review` quando existir (matrix ou workflows separados por path filter). Kong e Keycloak não entram nessa esteira: imagens oficiais + `infra/kong/kong.yml` e `infra/keycloak/yelp-realm.json`.

5. **Quality gates**  
   - Falha de teste bloqueia push de imagem.  
   - Opcional: `golangci-lint` action.

6. **Secrets documentados**  
   - `GITHUB_TOKEN` (GHCR) ou `AWS_ACCESS_KEY_ID` / `AWS_SECRET_ACCESS_KEY` / `AWS_REGION` para ECR.  
   - Nunca commitar credenciais.

7. **Badge / status no README**  
   - Link do workflow no README raiz ou de `stories/`.

## Critérios de aceite

- [ ] PR no business service roda testes no Actions.
- [ ] Merge em `main` publica imagem tagueada com SHA.
- [ ] Workflow falha se testes falharem.
- [ ] Documentação de secrets e como rodar localmente o mesmo Dockerfile.

## Definition of Done

Esteira verde no business service; template reutilizável para os outros serviços; artefato pronto para EKS (story 10).

## Nota de timing

Não esperar o sistema completo: abrir esta story em paralelo logo após o primeiro `GET /health` da story 03.
