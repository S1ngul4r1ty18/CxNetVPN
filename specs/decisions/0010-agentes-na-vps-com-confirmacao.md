# 0010 — Agentes na VPS só com confirmação; Mikrotiks só o humano

Status: aceita
Data: 2026-12-24

## Contexto

A VPS de produção sustenta a gerência fora da banda de todos os sites. Os Mikrotiks ficam em localidades remotas; um erro de configuração pode isolar um site e exigir deslocamento. É preciso definir o que os agentes de IA podem executar nesses ambientes.

## Decisão

- **VPS de produção:** um agente pode provisionar, implantar e executar comandos por SSH, **pedindo a confirmação do humano a cada execução**. Uma confirmação vale para aquele comando, não para os seguintes.
- **Mikrotiks reais:** agentes nunca executam nada. Entregam o script e a instrução; quem aplica é o humano.
- Os scripts de deploy e de provisionamento mostram o que farão antes de fazer e exigem confirmação explícita.
- Nenhuma credencial da VPS fica no GitHub nem em arquivo do repositório.

A recomendação técnica era que só o humano executasse na VPS. O responsável preferiu permitir a execução por agente, com confirmação.

## Alternativas consideradas

- **Só o humano executa na VPS:** elimina o risco de erro de agente em produção, mas torna o humano executor de cada passo.
- **Agentes também nos Mikrotiks, com confirmação:** máxima automação; um erro pode isolar um site remoto. Descartado.

## Consequências

- **Risco aceito:** um comando errado confirmado sem leitura atenta pode derrubar o hub. Mitigações: scripts idempotentes; deploy com volta automática; cópia do banco antes de cada deploy; os túneis não dependem do processo; roteiro de reconstrução.
- A chave SSH usada pelo agente é a do humano, na máquina de desenvolvimento; o agente não cria nem guarda credenciais.
- A validação do script RouterOS em equipamento real depende do humano (piloto).
- Gatilho para rever: incidente em produção causado por execução de agente.
