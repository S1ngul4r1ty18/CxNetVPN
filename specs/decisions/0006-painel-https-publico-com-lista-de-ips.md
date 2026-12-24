# 0006 — Painel HTTPS público com lista de IPs

Status: aceita
Data: 2026-12-24

## Contexto

O painel controla quem alcança a rede de gerência do provedor. É preciso decidir por onde ele é acessível.

## Decisão

- O painel fica em **HTTPS público, restrito a uma lista de IPs de origem autorizados** (escritório, consultoria e outros que o Admin cadastrar).
- A lista é aplicada em duas camadas: no firewall do hub e na aplicação.
- O painel **também é alcançável por dentro da VPN**, pelo endereço do hub na VPN, para quem estiver fora dos IPs autorizados.
- A mesma lista restringe o SSH da VPS.
- A lista é editável pelo Admin no painel, com travas contra trancar a si mesmo, e pela CLI na VPS, sem travas (caminho de recuperação).
- Login com senha e TOTP obrigatório em qualquer caso.

A recomendação técnica era expor o painel **só por dentro da VPN**, deixando na internet apenas o WireGuard e o SSH. O responsável preferiu o acesso público com lista de IPs, pela comodidade do primeiro acesso e do uso a partir de locais fixos.

## Alternativas consideradas

- **Só por dentro da VPN:** menor superfície de ataque; exige criar o primeiro dispositivo por comando na VPS.
- **HTTPS público sem restrição de origem:** alvo permanente de ataques de senha e de falhas web. Descartado.

## Consequências

- **Risco aceito:** a porta 443 fica exposta aos IPs da lista. Um IP autorizado comprometido, ou um bloco amplo demais na lista, amplia a exposição. Mitigações: TOTP obrigatório, bloqueio por tentativas com alerta, proteções web da spec 007, lista revisada periodicamente.
- É possível trancar a si mesmo se o IP de origem mudar (IP dinâmico). Recuperação: entrar pela VPN, ou `cxnetvpn allowlist add` por SSH, ou o console serial da Oracle.
- O monitoramento do NOC precisa estar na lista para consultar o `/healthz`.
- O certificado do painel depende de haver domínio (ADR 0007): com domínio, Let's Encrypt, o que exige a porta 80 aberta ao mundo só para o desafio; sem domínio, autoridade interna.
- Gatilho para rever: tentativa de invasão relevante registrada, ou a lista de IPs se tornar difícil de manter.
