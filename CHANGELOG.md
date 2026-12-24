# Changelog

Formato: [Keep a Changelog](https://keepachangelog.com/pt-BR/1.1.0/). Versões: [SemVer](https://semver.org/lang/pt-BR/).
Resumo compactado; o detalhe das decisões fica em `specs/decisions/`.

## [Não lançado]

### Adicionado
- Specs iniciais (000 a 011), plano de fases e ADRs 0001 a 0010.
- Regras de trabalho dos agentes (AGENTS.md) e cinco papéis em `.claude/agents/`.
- Ambiente de desenvolvimento: Go 1.27.5, WireGuard, lint e ferramentas; roteiro em `docs/operacao/` (task 001).
- Repositório Git público no GitHub: `main` protegido, só squash merge, Dependabot e varredura de segredos; README e `.gitignore` revisado (task 002).
- GitHub com menos superfície para terceiros: Issues e Projects desativados, interação só de colaboradores (renovar até 2027-06-24), só ações do GitHub fixadas por SHA; configuração completa em `docs/operacao/repositorio-github.md` (task 010).
- Módulo Go e contrato entre rede e painel em `internal/core/`: tipos de domínio, estado desejado, interfaces, chave privada que não se revela em log nem em serialização, e teste de arquitetura da fronteira (task 003).
- Rede simulada em network namespaces (`test/netns/`): hub, sites com equipamento, dispositivos e internet, com túneis WireGuard do kernel; limpeza também em falha e interrupção; guia em `docs/rede/rede-simulada.md` (task 007).

### Decidido
- Hub WireGuard único em VPS Oracle; Mikrotiks (RouterOS 7) como clientes.
- Monólito Go + SQLite, páginas no servidor com HTMX, serviço systemd.
- Painel HTTPS com lista de IPs, senha + TOTP, papéis Admin e Operador.
- Nome de exibição do painel configurável (`display_name`), mostrado na tela e no início dos alertas; o nome real do provedor fica só na configuração da VPS, nunca no Git (specs 007, 008 e 010; task 012).
- Chaves privadas geradas pelo painel, exibidas uma vez, nunca guardadas.
- Backup diário cifrado, buscado por servidor do provedor.
- Verificação em dois níveis; merge automático por agentes com portão de fase.
- Repositório público no GitHub, sem licença de uso; a regra de dados reais passa a ser a principal barreira e o hook de pre-commit com `gitleaks` vem para a Fase 0 (ADR 0011, task 009).
- Claude Fable orquestra e revisa, Claude Opus 5.6 desenvolve; até 10 sub-agentes ao mesmo tempo (ADR 0012, task 009).
