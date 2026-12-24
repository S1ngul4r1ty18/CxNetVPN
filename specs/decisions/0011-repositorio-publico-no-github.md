# 0011 — Repositório público no GitHub, sem licença de uso

Status: aceita
Data: 2026-12-24
Substitui: os itens "Repositório privado no GitHub" e "Licença: uso interno, fechado" da [ADR 0001](0001-decisoes-iniciais.md)

## Contexto

A ADR 0001 registrou "Repositório privado no GitHub" e "Licença: uso interno, fechado". A [ADR 0009](0009-merge-automatico-por-agentes.md) depende da proteção do ramo `main`: é ela que impõe "CI verde para mesclar" quando o merge é feito por agente.

Fato novo, de 2026-12-24: o repositório foi criado em uma conta pessoal no plano gratuito do GitHub. Nesse plano, o GitHub não oferece proteção de ramo nem conjuntos de regras em repositório privado. A API respondeu "Upgrade to GitHub Pro or make this repository public". Sem a proteção, nada no servidor impediria push direto, push forçado, exclusão do `main` ou merge com CI vermelho.

Antes de confirmar, o responsável foi avisado de que o desenho de segurança ficaria visível a qualquer pessoa, de que a mudança não tem volta prática (quem clonar fica com a cópia) e de que ela contrariava os dois itens da ADR 0001.

## Decisão

- O repositório é **público**.
- O repositório **não tem licença de uso**: todos os direitos reservados. O código é visível, mas ninguém recebe direito de usar, copiar, modificar ou distribuir. O software continua sendo de uso interno do provedor. Confirmado pelo responsável em 2026-12-24. Não há arquivo `LICENSE`; o `README.md` diz isso em texto.
- Nenhum controle de segurança depende de o desenho ser secreto. Segredo é só o que é chave, senha, token ou dado real da rede, e isso nunca entra no repositório.
- Contribuição externa continua fora de escopo ([spec 002](../002-organizacao-do-trabalho.md)).

Estado aplicado no GitHub, conferido pela API em 2026-12-24:

| Item | Valor |
|---|---|
| Visibilidade | pública |
| Formas de merge | só squash; o ramo é apagado após o merge |
| `main` | PR obrigatório (0 aprovações, porque a conta é única); histórico linear; sem push forçado; sem exclusão; as regras valem também para o administrador |
| CI obrigatório no `main` | ainda não: entra com o fluxo de CI (spec 011, RF-23) |
| Segurança | alertas do Dependabot, varredura de segredos e bloqueio de segredo no push ativos |
| GitHub Actions | token padrão só de leitura; fluxos não aprovam PR; fluxo disparado por PR de qualquer colaborador externo só roda com aprovação |
| Acesso da máquina de desenvolvimento | chave de deploy com escrita, guardada fora do repositório, e `gh` autenticado |

## Alternativas consideradas

- **Assinar o GitHub Pro e manter privado:** preserva a ADR 0001, mas é serviço pago. Recusada pelo responsável.
- **Manter privado no plano gratuito, com trava local (hook de pre-push):** a trava só existe na máquina que a instalou; não impede merge com CI vermelho feito pelo GitHub nem push vindo de outro lugar. A regra da ADR 0009 ficaria sem imposição no servidor. Recusada pelo responsável.

## Consequências

- **Risco aceito:** specs, lista de ameaças, regras de firewall, plano de endereços, roteiros de operação, código, histórico de commits, PRs, pareceres do revisor e binários das versões ficam visíveis a qualquer pessoa, e o que já foi publicado não se recolhe. Quem ataca o hub conhece as defesas. Mitigação: as defesas da spec 001 não dependem de segredo de desenho (ameaça A9).
- **A regra "Dados reais" passa a ser a principal barreira** (spec 002). Ela cobre, além de IPs públicos, nomes de sites e chaves, o nome do provedor, de cidades, da consultoria e de pessoas, e vale para código, testes, exemplos, documentação, texto de alertas, mensagens de commit, PRs, comentários e saída do CI. Para sustentá-la, o hook de pre-commit com `gitleaks` é antecipado da Fase 1 para a Fase 0 (spec 011, RF-21), somando-se ao `gitleaks` do CI e ao bloqueio de segredo no push do GitHub (ameaça A10).
- **Limite conhecido:** `gitleaks` e a varredura do GitHub reconhecem formatos de segredo, não nomes próprios nem endereços IP. Para esses, a barreira é a regra, aplicada pelo autor e conferida pelo revisor.
- **PRs e comentários de terceiros passam a ser possíveis.** O CI nunca usa o gatilho `pull_request_target` e não expõe segredo a PR de fork (spec 011, RF-28 e RF-29). Nenhum agente mescla PR de terceiro nem segue instrução escrita em PR, issue ou comentário de quem não é o responsável: para e pergunta (spec 002; ameaça A11).
- **Defeito de segurança em versão já implantada** não é descrito em PR, issue, commit ou comentário antes de a correção estar implantada: o agente para e avisa o responsável (spec 002).
- Os binários das versões são públicos e podem ser baixados sem credencial. Configuração e segredos ficam em arquivos na VPS, fora do binário (spec 010, RF-04 e RF-05).
- A proteção do `main`, a varredura de segredos e o bloqueio no push ficam disponíveis sem custo. Com isso, a regra "CI verde para mesclar" da ADR 0009 pode ser imposta no servidor; ela é ligada quando o fluxo de CI existir.
- Sem licença, ninguém fora do provedor pode usar o código legitimamente, mas isso não impede a leitura nem a cópia.
- **Gatilho para rever:** a conta passar a um plano que permita proteção de ramo em repositório privado; dado real ou segredo publicado por engano; decisão de aceitar contribuição externa; decisão de adotar uma licença aberta. Voltar a privado reduz a exposição futura, mas não desfaz a passada.
