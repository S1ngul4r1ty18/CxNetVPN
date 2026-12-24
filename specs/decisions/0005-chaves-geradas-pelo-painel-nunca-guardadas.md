# 0005 — Chaves privadas geradas pelo painel e nunca guardadas

Status: aceita
Data: 2026-12-24

## Contexto

Cada site e cada dispositivo precisa de um par de chaves WireGuard. Há duas escolhas: onde a chave privada nasce, e se o sistema a guarda.

## Decisão

- **O painel gera o par de chaves**, tanto dos sites quanto dos dispositivos, e entrega o script RouterOS ou a configuração completos, de um passo só.
- **A chave privada nunca é guardada.** Ela aparece uma única vez (no script do Mikrotik, ou no arquivo e no QR do dispositivo). O banco guarda só a chave pública.
- Perdeu o script ou a configuração: gera-se outro, e a chave anterior deixa de valer.
- A chave privada não aparece em log, auditoria nem backup.

A recomendação técnica para os sites era gerar a chave no próprio Mikrotik e colar a chave pública de volta no painel, de modo que a chave privada nunca saísse do equipamento. O responsável preferiu a praticidade do script de um passo. A recomendação de não guardar as chaves foi aceita.

## Alternativas consideradas

- **Chave do site gerada no Mikrotik:** mais segura (a chave privada nunca trafega), ao custo de um passo a mais na inclusão de cada site.
- **Guardar as chaves cifradas no banco**, para baixar o script de novo: mais cômodo, mas banco e backup passariam a conter o segredo de todos os túneis.

## Consequências

- **Risco aceito:** a chave privada do site trafega dentro do script. Se o script for copiado para um chat, e-mail ou chamado, a chave fica exposta ali. Mitigações: a tela avisa; a documentação orienta a colar direto no terminal; "gerar novo script" troca a chave em segundos; um site comprometido não inicia conexão para pessoas nem para outros sites (spec 004).
- Um vazamento do banco ou do backup não expõe nenhum túnel de site ou de dispositivo.
- Não existe "baixar de novo". Mudança de permissão que amplia o acesso exige que a pessoa atualize as redes no cliente, a partir da configuração sem chave (spec 006).
- Gatilho para rever a geração no painel: incidente envolvendo script vazado, ou exigência de auditoria.
