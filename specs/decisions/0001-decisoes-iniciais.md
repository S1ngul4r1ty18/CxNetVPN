# 0001 — Decisões iniciais

Status: aceita (os itens "Repositório privado no GitHub" e "Licença" foram substituídos pela [ADR 0011](0011-repositorio-publico-no-github.md))
Data: 2026-12-24

## Contexto

Entrevista de início do projeto, conduzida em 2026-12-24. Este registro agrupa as decisões menores. As decisões de maior impacto têm ADR própria (0002 a 0010).

## Decisão

### Produto
- Usuários: até 10 pessoas, somando equipe interna e consultoria de NOC.
- Escala: de 21 a 50 sites em 2 anos.
- A VPN alcança as redes de gerência atrás do Mikrotik de cada site, não só o Mikrotik.
- Todos os Mikrotiks de gerência rodam RouterOS 7; é requisito para entrar no hub.
- O túnel fica sempre ativo e é usado no dia a dia, não só em contingência.
- Cada site precisa de saída independente da fibra própria (link de outro provedor ou redundância local).
- MVP: cadastro de sites e pessoas, script RouterOS, permissão por grupo, revogação, lista de conectados, alerta de site offline, histórico de conexões, teste de alcance, auditoria.
- Fora de escopo: tráfego entre sites e de clientes; segundo hub; RouterOS 6; substituir o monitoramento existente; configurar os Mikrotiks além do túnel.
- Prazo: sem data fixa; entregas por fase, com piloto de 2 a 3 sites.
- Equipe: uma pessoa, com implementação por agentes de IA.
- Interface só em português do Brasil. Dados pessoais limitados a nome e contato.

### Acesso
- Uma credencial por pessoa e por aparelho; até 3 dispositivos por pessoa.
- Permissão: pessoa pertence a uma equipe; equipe tem acesso a grupos de sites.
- A permissão vale para todas as redes de gerência do site, em qualquer porta.
- Validade de acesso opcional por pessoa.
- Só as redes de gerência permitidas passam pela VPN do dispositivo; a internet da pessoa segue pelo caminho normal.
- Permissões aplicadas no firewall do hub, que nega por padrão. Site não inicia conexão para pessoa nem para outro site.

### Arquitetura
- O banco é a fonte da verdade; o sistema reaplica WireGuard, rotas e firewall a partir dele, de forma idempotente.
- Os túneis vivem no kernel e não dependem do processo: reiniciar ou atualizar não os derruba.
- Todas as entidades de dados pertencem ao monólito.

### Painel
- Login com contas locais, senha e TOTP obrigatório.
- Papéis: Admin (gerencia tudo) e Operador (consulta e teste de alcance). Quem só usa a VPN não entra no painel.
- Primeiro Admin, lista de IPs e redefinição de TOTP por comando na VPS.
- Páginas geradas no servidor com HTMX; sem aplicação de frontend separada.
- Acrescentado em 2026-12-24, depois da entrevista: o painel se apresenta com um nome de exibição que identifica o provedor, lido da configuração da VPS (`display_name`) e mostrado na tela do painel e no início das mensagens de alerta. Repositório, módulo, binário e specs seguem com o nome neutro `CxNetVPN`; o nome real nunca é escrito no Git (specs 007, 008 e 010).
  - O que o responsável decidiu foi isto: o nome aparece na tela do painel e no início dos alertas, e fica fora do Git. A lista de onde o nome de exibição **não** aparece (spec 007, RF-33: certificados, `/healthz`, emissor do TOTP, nomes de arquivo gerados, comentário do script RouterOS) não é fala dele: foi derivada pelo arquiteto dessa regra. O responsável foi informado de que o emissor do TOTP ficou com o nome neutro e manteve assim. Qualquer item dessa lista, o emissor do TOTP em especial, pode ser revisto a pedido dele por mudança da spec 007, sem nova ADR.

### Monitoramento
- Alerta de site offline após 5 minutos sem túnel, e alerta de retorno, por Telegram.
- Falha do Telegram: novas tentativas com espera crescente; nunca trava o sistema.
- Teste de alcance só sob demanda.
- Histórico de conexões, auditoria e alertas por 12 meses; logs do sistema por 30 dias.
- A saúde do hub é vigiada pelo monitoramento que o NOC já usa, consultando `/healthz`.

### Qualidade e operação
- Verificação em dois níveis: rápido por padrão, completo antes de PR, de release e sempre no CI.
- Cobertura mínima de 80% nos pacotes centrais; sem meta global.
- Deploy por comando manual via SSH, com volta automática à versão anterior.
- Ambientes: desenvolvimento e produção; sem homologação.
- SemVer, tags e CHANGELOG no formato Keep a Changelog.
- Migrations versionadas, só para frente, com cópia do banco antes.
- Ensaio de reconstrução do hub a cada 3 meses.

### Infraestrutura e projeto
- VPS criada do zero com Ubuntu 24.04 LTS.
- Desenvolvimento na máquina local Debian 13, com rede simulada em network namespaces.
- ~~Repositório privado no GitHub~~, com GitHub Actions. **Substituído pela [ADR 0011](0011-repositorio-publico-no-github.md):** o repositório é público. O GitHub Actions continua valendo.
- ~~Licença: uso interno, fechado.~~ **Substituído pela [ADR 0011](0011-repositorio-publico-no-github.md):** o software continua de uso interno e sem licença concedida, mas o código é público.
- Documentação em Markdown em `./docs/`, sem site de documentação.
- Ferramenta de agente: só Claude Code. Cinco papéis: arquiteto, implementador-rede, implementador-painel, infra, revisor. O modelo de cada papel está na [ADR 0012](0012-modelos-por-papel.md).
- Idioma: specs, docs, commits e interface em português; identificadores de código em inglês.

### Tópicos pulados por proporcionalidade
- **Mensageria e eventos:** um único processo; não há a quem publicar. Sem `eventbus/` e sem `asyncapi.yaml`.
- **Cache:** volume pequeno, banco local. Sem `cache/`.
- **API pública e OpenAPI:** o painel é gerado no servidor e não há integração de entrada. Sem `openapi.yaml`. Se uma API JSON surgir, nasce com o contrato.
- **Docker:** não usado em produção nem exigido no desenvolvimento (ADR 0003). Sem `docker-compose.yml` e sem `.env`.
- **Prometheus e tracing:** um processo, uma máquina; logs e `/healthz` bastam.
- **Homologação:** coberta por rede simulada, volta automática e piloto.

## Alternativas consideradas

- Só infraestrutura, sem sistema de gestão: mais rápido, mas toda inclusão e revogação seria manual.
- Ferramenta pronta de gestão de WireGuard: não cobre o script RouterOS, a tradução 1:1 por site nem o modelo de permissão por equipe e grupo de sites.
- Permissão direta por pessoa ou por site: mais repetição para manter.
- Permissão por rede ou por porta: vira um firewall completo para administrar.
- Teste de alcance periódico com alerta: duplicaria o monitoramento existente.

## Consequências

- O sistema é pequeno e centralizado: um binário, um banco, uma máquina.
- As pastas e arquivos de mensageria, cache, contratos de API e Docker não existem no repositório.
- Cada item pulado tem um gatilho claro de revisão: surgir a necessidade correspondente (segunda instância, integração de entrada, mais de uma máquina).
