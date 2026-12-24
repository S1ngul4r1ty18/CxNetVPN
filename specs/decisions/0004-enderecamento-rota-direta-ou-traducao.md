# 0004 — Endereçamento: rota direta ou tradução 1:1 por site

Status: provisória (revisar após o levantamento das redes de gerência dos sites, no piloto — Fase 5 do PLAN)
Data: 2026-12-24

## Contexto

Para o hub rotear até a rede de gerência de cada site, cada rede precisa ser única do ponto de vista da VPN. Na entrevista, o responsável **não soube dizer** se os blocos de IP de gerência se repetem entre sites (por exemplo, dois PoPs usando `192.168.88.0/24`). Renumerar redes de gerência em produção não é desejável.

## Decisão

Cada rede de gerência de um site tem um modo:

- **`direto`:** o hub roteia para o bloco real. Usado quando o bloco é único.
- **`traduzido`:** o CxNetVPN atribui um bloco único, do mesmo tamanho, de um espaço reservado (`10.254.0.0/16` por padrão). O script do Mikrotik faz a tradução 1:1 (`netmap`) do bloco atribuído para o bloco real. As pessoas acessam o equipamento pelo endereço traduzido, que o painel mostra ao lado do real.

O cadastro detecta sobreposição e recusa o modo `direto` quando há conflito, sugerindo o `traduzido`. Os dois modos convivem.

## Alternativas consideradas

- **Só rota direta:** inviável se houver repetição.
- **Tradução para todos os sites:** uniforme, mas obriga todos a usar endereços diferentes dos reais mesmo sem necessidade.
- **Renumerar as redes de gerência:** trabalho de campo e risco, fora do escopo.
- **Isolamento por VRF ou por interface WireGuard por site:** resolveria a repetição sem tradução, mas a pessoa não conseguiria alcançar dois sites com o mesmo bloco ao mesmo tempo, e a complexidade no hub cresceria muito.

## Consequências

- O sistema carrega a complexidade dos dois modos desde o início (alocador, script, configuração de dispositivo, tela de equipamento).
- No modo `traduzido`, o endereço usado pela pessoa difere do real; protocolos que carregam o IP dentro do conteúdo podem não funcionar pela tradução. A documentação de uso avisa.
- **Gatilho de revisão:** com o levantamento real das redes dos sites-piloto e dos demais. Se todas forem únicas, o modo `traduzido` pode ser mantido só como recurso de reserva; se quase todas se repetirem, avaliar torná-lo padrão no cadastro. Em qualquer caso, esta ADR passa a `aceita` ou é substituída.
