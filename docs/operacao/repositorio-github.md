# Repositório no GitHub

Configuração completa do repositório no GitHub, para conferir e para refazer do zero. Estado lido pela API em 2026-12-24. O porquê de o repositório ser público está na [ADR 0011](../../specs/decisions/0011-repositorio-publico-no-github.md); as regras do CI, na [spec 011](../../specs/011-verificacao-e-ci.md).

Nos comandos, troque `OWNER/REPO` pelo dono e nome do repositório. É preciso o `gh` autenticado com uma conta administradora do repositório.

Os comandos "Aplicar" de Issues, Projects, limite de interação e ações permitidas foram executados na tarefa 010 (Wiki e Discussions já estavam desativados e não foram alterados). Os demais descrevem configuração que já existia: foram escritos a partir do estado lido e não foram reexecutados. Os comandos "Conferir" foram todos executados.

## Resumo

| Item | Valor | Desde |
|---|---|---|
| Visibilidade | pública, sem licença | tarefa 002 |
| Merge | só squash; ramo apagado após o merge; sem merge automático do GitHub | tarefa 002 |
| `main` | PR obrigatório, 0 aprovações, histórico linear, sem push forçado, sem exclusão, vale para o administrador | tarefa 002 |
| CI obrigatório no `main` | ainda não; entra na tarefa 008 | — |
| Alertas do Dependabot | ativos | tarefa 002 |
| Varredura de segredos e bloqueio no push | ativos | tarefa 002 |
| Actions: token padrão | só leitura; fluxos não aprovam PR | tarefa 002 |
| Actions: PR de fork | todo colaborador externo precisa de aprovação | tarefa 002 |
| Actions: ações permitidas | só as do GitHub | tarefa 010 |
| Actions: fixação por SHA | exigida | tarefa 010 |
| Issues e Projects | desativados | tarefa 010 |
| Wiki e Discussions | desativados | antes da tarefa 010 |
| Limite de interação | só colaboradores, **expira em 2027-06-24** | tarefa 010 |
| Acesso para push | uma chave de deploy, com escrita | tarefa 002 |

## Visibilidade

Tornar público não tem volta prática: quem clonar fica com a cópia. Só o humano decide.

```sh
# Aplicar
gh api -X PATCH repos/OWNER/REPO -f visibility=public
# Conferir: visibility public, license null
gh api repos/OWNER/REPO --jq '{visibility, license}'
```

## Formas de merge

```sh
# Aplicar
gh api -X PATCH repos/OWNER/REPO \
  -F allow_squash_merge=true -F allow_merge_commit=false -F allow_rebase_merge=false \
  -F allow_auto_merge=false -F delete_branch_on_merge=true
# Conferir
gh api repos/OWNER/REPO --jq '{allow_squash_merge, allow_merge_commit, allow_rebase_merge, allow_auto_merge, delete_branch_on_merge}'
```

## Proteção do `main`

São 0 aprovações porque a conta é única e o GitHub não deixa o autor aprovar o próprio PR; o parecer do revisor é um comentário ([spec 002](../../specs/002-organizacao-do-trabalho.md)).

**Atenção:** este `PUT` substitui a proteção inteira. Com `required_status_checks: null`, ele remove a exigência de CI verde. Depois que a tarefa 008 a ativar, atualize este bloco antes de reaplicá-lo.

```sh
# Aplicar
gh api -X PUT repos/OWNER/REPO/branches/main/protection --input - <<'JSON'
{
  "required_status_checks": null,
  "enforce_admins": true,
  "required_pull_request_reviews": { "required_approving_review_count": 0 },
  "restrictions": null,
  "required_linear_history": true,
  "allow_force_pushes": false,
  "allow_deletions": false
}
JSON
# Conferir
gh api repos/OWNER/REPO/branches/main/protection --jq '{
  aprovacoes: .required_pull_request_reviews.required_approving_review_count,
  ci: .required_status_checks,
  administrador: .enforce_admins.enabled,
  linear: .required_linear_history.enabled,
  push_forcado: .allow_force_pushes.enabled,
  exclusao: .allow_deletions.enabled}'
```

Esperado: `aprovacoes` 0, `ci` nulo até a tarefa 008, `administrador` e `linear` verdadeiros, `push_forcado` e `exclusao` falsos.

## Segurança

### Alertas do Dependabot

```sh
# Aplicar
gh api -X PUT repos/OWNER/REPO/vulnerability-alerts
# Conferir: HTTP 204 se ativo, 404 se inativo
gh api -i repos/OWNER/REPO/vulnerability-alerts
```

As correções automáticas de segurança do Dependabot (`automated-security-fixes`) estão desativadas. A atualização semanal de dependências entra pelo `dependabot.yml`, na tarefa 008.

### Varredura de segredos e bloqueio no push

```sh
# Aplicar
gh api -X PATCH repos/OWNER/REPO --input - <<'JSON'
{
  "security_and_analysis": {
    "secret_scanning": { "status": "enabled" },
    "secret_scanning_push_protection": { "status": "enabled" }
  }
}
JSON
# Conferir: enabled nos dois
gh api repos/OWNER/REPO --jq '.security_and_analysis | .secret_scanning.status, .secret_scanning_push_protection.status'
```

A varredura reconhece formatos de segredo, não nomes nem endereços IP. Para esses vale a regra "Dados reais" da spec 002.

## GitHub Actions

### Token padrão e aprovação de PR

```sh
# Aplicar
gh api -X PUT repos/OWNER/REPO/actions/permissions/workflow \
  -f default_workflow_permissions=read -F can_approve_pull_request_reviews=false
# Conferir
gh api repos/OWNER/REPO/actions/permissions/workflow
```

### PR de fork

```sh
# Aplicar
gh api -X PUT repos/OWNER/REPO/actions/permissions/fork-pr-contributor-approval \
  -f approval_policy=all_external_contributors
# Conferir
gh api repos/OWNER/REPO/actions/permissions/fork-pr-contributor-approval
```

### Ações permitidas e fixação por SHA

Só rodam ações mantidas pelo GitHub (`actions/*` e `github/*`). As de terceiros são recusadas, inclusive as de criadores verificados. Toda ação, também as do GitHub, precisa ser citada pelo SHA completo do commit; por tag (`@v4`) o fluxo falha.

```sh
# Aplicar, nesta ordem
gh api -X PUT repos/OWNER/REPO/actions/permissions \
  -F enabled=true -f allowed_actions=selected -F sha_pinning_required=true
gh api -X PUT repos/OWNER/REPO/actions/permissions/selected-actions --input - <<'JSON'
{ "github_owned_allowed": true, "verified_allowed": false, "patterns_allowed": [] }
JSON
# Conferir
gh api repos/OWNER/REPO/actions/permissions --jq '{enabled, allowed_actions, sha_pinning_required}'
gh api repos/OWNER/REPO/actions/permissions/selected-actions
```

Se um fluxo precisar de uma ação de terceiro, liberá-la afrouxa este controle: peça a decisão do humano, acrescente só aquela ação a `patterns_allowed` e registre aqui. Antes disso, prefira instalar a ferramenta com a soma conferida em um passo `run:`.

## Issues, Projects, Wiki e Discussions

O projeto não usa nenhum dos quatro: a fila de trabalho é `./tasks/`, fora do Git. Desativá-los fecha canais de texto de terceiros (ameaça A11 da [spec 001](../../specs/001-arquitetura.md)). Desativar não apaga conteúdo.

```sh
# Aplicar
gh api -X PATCH repos/OWNER/REPO \
  -F has_issues=false -F has_projects=false -F has_wiki=false -F has_discussions=false
# Conferir: false nos quatro
gh api repos/OWNER/REPO --jq '{has_issues, has_projects, has_wiki, has_discussions}'
```

A leitura logo depois da mudança pode trazer o valor antigo de `has_projects`. Espere alguns segundos e leia de novo.

## Limite de interação

Só colaboradores do repositório podem comentar e abrir PR. É um limite temporário: o GitHub aceita no máximo seis meses por vez e, ao expirar, **o limite some sem que nada no projeto avise**.

- Aplicado em 2026-12-24; expira em **2027-06-24 às 19:52 UTC**.
- Quem renova: o papel infra, com a confirmação do humano, até 2027-06-17 (uma semana antes).
- Como renovar: rode o comando abaixo de novo, confira que `expires_at` avançou e atualize a data nesta seção e no resumo.

```sh
# Aplicar ou renovar
gh api -X PUT repos/OWNER/REPO/interaction-limits -f limit=collaborators_only -f expiry=six_months
# Conferir: limit e expires_at; {} significa que não há limite ativo
gh api repos/OWNER/REPO/interaction-limits
```

## Acesso para push

O push da máquina de desenvolvimento usa uma chave de deploy dedicada, com escrita, guardada fora do repositório. PRs e configuração usam o `gh` autenticado. A chave de deploy também está sujeita à proteção do `main`.

Quem cria e cadastra a chave é o humano. Só a parte pública (`.pub`) vai para o GitHub.

```sh
# Aplicar
gh api -X POST repos/OWNER/REPO/keys -f title="desenvolvimento" -F key=@CHAVE.pub -F read_only=false
# Conferir: uma chave, com read_only falso
gh api repos/OWNER/REPO/keys --jq 'map({read_only, verified})'
```

Para trocar a chave: cadastre a nova, confira com `git fetch`, e só então remova a antiga.

## Refazer do zero

1. Criar o repositório, cadastrar a chave de deploy e enviar o `main`.
2. Definir a visibilidade. No plano gratuito, a proteção do `main` só existe em repositório público.
3. Aplicar as seções na ordem deste documento.
4. Rodar todos os comandos "Conferir" e comparar com o resumo.
5. Atualizar a data de expiração do limite de interação.
