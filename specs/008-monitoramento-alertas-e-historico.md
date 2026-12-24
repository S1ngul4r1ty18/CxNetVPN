# 008 — Monitoramento, alertas, histórico e auditoria

Status: rascunho
Depende de: 001, 003, 005, 006

## Contexto

Como os túneis ficam sempre ativos, o hub sabe a qualquer momento quais sites e dispositivos estão conectados. Isso permite mostrar quem está conectado, avisar quando um site cai (sinal de que o link independente daquele site falhou), guardar o histórico de conexões e testar o alcance dos equipamentos. A auditoria registra quem fez o quê no painel.

O CxNetVPN não substitui o monitoramento do NOC: alerta só a queda do túnel de site e eventos do próprio hub.

## Requisitos

### Estado dos túneis
- RF-01: o monitor lê do kernel, a cada 30 segundos, para cada par: instante do último handshake, endereço público de origem, bytes recebidos e enviados.
- RF-02: um par está **conectado** se o último handshake tem até 180 segundos; caso contrário, **desconectado**.
- RF-03: a tela "conectados" lista sites e dispositivos conectados, com pessoa, IP de origem, desde quando e tráfego, atualizada sem recarregar.

### Histórico de conexões
- RF-04: uma **conexão** é aberta quando o par passa a conectado e fechada quando passa a desconectado. Guarda: par (site ou dispositivo), início, fim, IP público de origem no início, bytes recebidos e enviados no período.
- RF-05: mudança do IP público de origem durante a conexão é registrada como evento da conexão.
- RF-06: a tela de histórico filtra por site, pessoa, dispositivo e período, e pagina de 50 em 50.
- RF-07: ao iniciar, o monitor fecha as conexões que ficaram abertas de uma execução anterior, usando o último instante conhecido, e reabre as dos pares que seguem conectados.

### Alertas
- RF-08: alerta **site offline** quando um site `ativo` está desconectado há 5 minutos seguidos (configurável). Sites `pendente` e `desativado` não alertam.
- RF-09: alerta **site de volta** quando um site que gerou alerta de offline reconecta, com a duração da queda.
- RF-10: se 3 ou mais sites caem na mesma janela de 60 segundos, sai uma única mensagem agrupada listando todos (evita enxurrada em falha ampla).
  - Cada site continua tendo o seu alerta: um registro por site, com o site como alvo e o próprio estado de envio. O que se agrupa é a mensagem, não o alerta.
  - A janela conta entre os instantes de criação dos alertas de site offline (o momento em que cada site completa o tempo da RF-08). A fila segura o envio de um alerta de site offline por 60 segundos a partir da criação do primeiro ainda não enviado. Ao fim, se há 3 ou mais segurados, saem em uma única mensagem que lista os sites; se há 1 ou 2, sai uma mensagem por alerta.
  - O resultado do envio da mensagem agrupada (enviada, nova tentativa, falhou) vale para todos os alertas dela.
  - O alerta de site de volta (RF-09) não é agrupado nem segurado.
- RF-11: depois de o serviço iniciar, nenhum alerta de site offline sai antes de 5 minutos (evita falso alerta em reinício).
- RF-12: um site que oscila (mais de 3 quedas em 1 hora) passa a gerar um único alerta "site instável" por hora, até ficar 1 hora estável.
- RF-13: alertas do próprio hub: conta bloqueada por tentativas de login (spec 007); backup não buscado há 48 horas (spec 010); certificado a vencer em 14 dias; reconciliação falhando há 5 minutos; disco acima de 85%.
- RF-14: todo alerta é gravado com estado de envio (`pendente`, `enviado`, `falhou`) e aparece na tela de alertas.
- RF-15: o envio ao Telegram usa fila persistente. Em falha, tenta de novo com espera crescente (1, 2, 4, 8, 16, 30 minutos, depois a cada 30). Após 24 horas sem sucesso, marca `falhou`. Mensagens pendentes aparecem no painel inicial.
- RF-16: as mensagens não contêm endereços IP públicos nem segredos; trazem nome do site, horário e duração.
- RF-17: Admin pode colocar um site em **manutenção** por um período (até 7 dias), durante o qual ele não gera alertas.
- RF-28: toda mensagem enviada ao Telegram começa pelo nome de exibição do painel (spec 007, RF-33) entre colchetes, seguido de um espaço e do texto do alerta, para o NOC saber de qual sistema ela veio. Exemplo com valor fictício: `[Provedor Exemplo - VPN de Gerência] Site offline: ...`. Sem `display_name` configurado, o prefixo é `[CxNetVPN]`. A mensagem agrupada de RF-10 leva o prefixo uma única vez. O prefixo é acrescentado no momento do envio, a partir da configuração, e não é gravado com o alerta.
  - Se o envio usar formatação do Telegram (`parse_mode`), o prefixo inteiro, colchetes incluídos, é escapado conforme essa formatação. O mesmo vale para todo texto do cadastro que entra na mensagem, como o nome do site. Nenhum caractere do nome de exibição ou de um nome de site pode ser lido como marcação nem fazer o Telegram recusar a mensagem (um sublinhado ou um ponto no nome de um site, por exemplo).

### Teste de alcance
- RF-18: Operador ou Admin dispara o teste por site (todos os equipamentos) ou por equipamento. O hub envia 3 ecos ICMP por equipamento, com 2 segundos de espera cada, até 20 equipamentos em paralelo.
- RF-19: o resultado mostra, por equipamento: respondeu ou não, perda e tempo médio. Aparece na tela sem recarregar e não é guardado além do último resultado por equipamento.
- RF-20: o alvo é sempre o IP de um equipamento cadastrado, lido do banco pelo identificador. A requisição nunca carrega um endereço (ameaça A7; impede usar o hub como varredor).
- RF-21: no máximo um teste por site a cada 10 segundos.
- RF-22: se o site está desconectado, o teste não é enviado e a tela informa o motivo.

### Auditoria
- RF-23: cada ação administrativa gera um registro: quando, quem, ação, alvo, resumo do antes e do depois, IP de origem. Sem segredos. O navegador (`User-Agent`) não faz parte do registro: fica só na sessão (spec 007, RF-18).
  - **Quem** é um de três autores: uma pessoa (gravado como `person`, com o identificador dela), a CLI na VPS (`cli`) ou o próprio sistema (`system`).
  - O autor é o sistema quando ninguém autenticado praticou a ação. São dois casos: o serviço agiu sozinho (expiração de validade); ou o evento de segurança aconteceu antes de o login ser concluído (falha de login em qualquer das duas etapas e bloqueio de conta; spec 007). Uma pessoa só é autora depois de concluir o login: quem erra a senha de uma conta não é registrado como a dona da conta.
  - Nesses eventos anteriores ao login, o alvo é a conta, quando o e-mail informado corresponde a uma pessoa, e fica vazio quando não corresponde. O e-mail digitado nunca é gravado (pode ser uma senha digitada no campo errado). O IP de origem é gravado nos dois casos.
  - **Ação** é um nome estável em inglês, em `snake_case`, definido pelo pacote que registra; a tela mostra o rótulo em português. Os nomes que as specs citam em português correspondem a: `acesso expirado` = `access_expired` (spec 004); `acesso negado` = `access_denied` (spec 007).
  - **IP de origem** é o da requisição. Fica vazio nos registros da CLI e nas ações que o serviço pratica sozinho.
- RF-24: ações registradas: tudo o que cria, altera, remove, suspende, revoga ou gera script ou configuração; mudanças de permissão; mudanças na lista de IPs e nas configurações; eventos de segurança da spec 007; expiração de validade; comandos da CLI que alteram estado.
- RF-25: a auditoria só recebe acréscimos. Não há tela nem comando para editar ou apagar registros; só o expurgo por idade.
- RF-26: a tela de auditoria (Admin) filtra por pessoa, ação, alvo e período.

### Retenção
- RF-27: uma rotina diária apaga conexões, alertas e registros de auditoria com mais de 12 meses, e tentativas de login com mais de 24 horas. Registra em log quantos itens apagou.

### Não funcionais
- RNF-01: o monitor consome menos de 1% de CPU em média com 80 pares.
- RNF-02: o alerta de site offline chega ao Telegram em até 10 minutos após a queda real (5 de espera, 3 de detecção, até 1 da janela de agrupamento da RF-10, folga).
- RNF-03: 12 meses de histórico para 80 pares ocupam menos de 200 MB no banco.
- RNF-04: a consulta de histórico de 30 dias responde em menos de 300 ms (p95).

## Comportamento

### Casos de erro e bordas

| Situação | Comportamento |
|---|---|
| Telegram não configurado | Alertas são gravados e aparecem no painel; o painel inicial avisa que o envio está desligado |
| Token do Telegram inválido | Envio falha; pendência no painel; log de erro sem o token |
| Hub reinicia | Conexões abertas são fechadas e reabertas conforme RF-07; nenhum alerta por 5 minutos |
| Relógio do hub ajustado | Durações usam relógio monotônico quando possível; instantes gravados em UTC |
| Equipamento que não responde a ICMP por política | O teste mostra "sem resposta"; o campo de observação do equipamento serve para anotar |
| Site em modo `traduzido` | O teste usa o IP na VPN do equipamento, derivado pela regra da spec 005 (RF-03) com a mesma função de `internal/core` que o painel usa; a tela mostra o IP real e o IP na VPN |

### Logs

- Logs estruturados em JSON, pelo `log/slog`, na saída padrão, coletados pelo journald. Campos fixos: horário, nível, componente, mensagem, identificador de correlação da requisição quando houver.
- Nunca registrar: chaves privadas, senhas, códigos TOTP, tokens, cookies, conteúdo de script ou de configuração.
- Retenção do journald: 30 dias (definida no provisionamento).

## Interfaces e contratos

- Telas (papel mínimo): conectados, histórico, alertas, teste de alcance (Operador); auditoria, manutenção de site (Admin).
- Interfaces em `internal/core/`: `TunnelStateReader`, `ConnectionRecorder`, `AlertSink`, `Pinger`, `AuditLogger`.
- Integração: Bot API do Telegram, método `sendMessage`, por HTTPS, com tempo limite de 10 segundos.
- Configuração (`config.toml`, seção `[alerts]`): `offline_after`, `telegram_chat_id`; o token do bot fica em `/etc/cxnetvpn/secrets.toml`. O prefixo das mensagens (RF-28) vem de `display_name`, da seção `[web]` (spec 007).
- Banco: `connections`, `connection_events`, `alerts`, `audit_log`, `equipment_checks` em [database/sqlite/](../database/sqlite/README.md).

### Valores gravados

Os nomes em português desta spec são os rótulos que a tela mostra. No banco e no código vale o valor em inglês das constantes de `internal/core` (convenção na spec 003, "Valores gravados"):

| Rótulo (specs e tela) | Valor gravado |
|---|---|
| estado de envio `pendente`, `enviado`, `falhou` | `pending`, `sent`, `failed` |
| alerta de site offline, de volta, instável | `site_offline`, `site_back`, `site_unstable` |
| alerta de conta bloqueada | `account_locked` |
| alerta de backup não buscado | `backup_not_pulled` |
| alerta de certificado a vencer | `certificate_expiring` |
| alerta de reconciliação falhando | `reconcile_failing` |
| alerta de disco acima do limite | `disk_usage` |
| par de uma conexão: site, dispositivo | `site`, `device` |
| autor na auditoria: pessoa, CLI, sistema | `person`, `cli`, `system` |

A mensagem agrupada da RF-10 não é um tipo de alerta: são vários alertas `site_offline` em uma mensagem.

## Dados

- Conexões, alertas, auditoria: 12 meses. Último resultado de teste por equipamento: sobrescrito a cada teste.
- O IP público de origem das conexões é dado de segurança, visível a Operador e Admin.

## Critérios de aceite
- [ ] Teste de unidade com relógio simulado: site desconectado por 4 min 59 s não alerta; aos 5 min alerta uma vez; ao reconectar gera "de volta" com a duração correta.
- [ ] Teste de unidade: 5 sites caindo em 30 segundos geram uma mensagem agrupada, e cinco alertas gravados, um por site; com o Telegram simulado fora do ar, os cinco ficam pendentes e passam a enviados juntos. 2 sites caindo em 30 segundos geram duas mensagens.
- [ ] Teste de unidade: nenhum alerta nos primeiros 5 minutos após iniciar.
- [ ] Teste de unidade: site com 4 quedas em 1 hora gera um alerta de instabilidade, não oito mensagens.
- [ ] Teste: com o Telegram simulado fora do ar, o alerta fica pendente, é reenviado na volta e não se duplica.
- [ ] Teste: com `display_name` fictício (`Provedor Exemplo - VPN de Gerência`), a mensagem recebida pelo Telegram simulado começa por `[Provedor Exemplo - VPN de Gerência] `; sem o campo, por `[CxNetVPN] `; a mensagem agrupada traz o prefixo uma única vez.
- [ ] Teste: com `display_name` fictício `Provedor_Exemplo [VPN] *1*` e um site chamado `site_exemplo-1.a`, a mensagem recebida pelo Telegram simulado traz, desfeito o escape da formatação usada no envio, o prefixo e o nome do site exatamente como configurados; nenhum caractere reservado dessa formatação vindo desses dois textos aparece sem escape.
- [ ] Teste: a expiração de validade gera registro de auditoria com autor `system` e ação `access_expired`; um comando da CLI que altera estado, com autor `cli`; os dois sem IP de origem.
- [ ] Teste: a requisição de teste de alcance com identificador de equipamento inexistente ou de outro site é recusada; não existe parâmetro de endereço.
- [ ] Teste: segundo teste de alcance do mesmo site em menos de 10 segundos é recusado.
- [ ] Teste: a rotina de retenção apaga só o que tem mais de 12 meses.
- [ ] Teste: não há rota nem método do repositório que altere ou apague um registro de auditoria fora da rotina de retenção.
- [ ] Teste de rede simulada: derrubar o namespace de um site fecha a conexão no histórico e gera o alerta.

## Fora de escopo
- Teste de alcance periódico e alerta por equipamento.
- Métricas Prometheus, gráficos de tráfego, tracing.
- Canais de alerta além do Telegram.
- Alerta de desconexão de dispositivos de pessoas.

## Decisões relacionadas
- [0001 — Decisões iniciais](decisions/0001-decisoes-iniciais.md)
