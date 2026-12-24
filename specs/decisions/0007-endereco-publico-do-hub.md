# 0007 — Endereço público do hub sem domínio definido

Status: provisória (revisar antes de conectar sites além do piloto — fim da Fase 5 do PLAN)
Data: 2026-12-24

## Contexto

Os Mikrotiks e os dispositivos precisam do endereço público do hub na configuração. O painel em HTTPS precisa de um certificado. Um nome de domínio resolveria as duas coisas, mas, perguntado sobre ter um domínio para o hub, o responsável respondeu: **"vemos isso depois"**.

## Decisão

- O endereço público do hub é **um valor de configuração** (`public_endpoint`), que aceita nome ou IP. Nada no código presume um ou outro.
- O painel tem **dois modos de certificado**: `acme` (domínio e Let's Encrypt) e `proprio` (autoridade certificadora interna, cujo certificado é instalado nos navegadores). Enquanto não houver domínio, vale `proprio`.
- Pelo endereço do hub na VPN, o painel sempre usa o certificado da autoridade interna.
- Na criação da VPS, reserva-se um IP público fixo, para o endereço não mudar em reinícios.

## Alternativas consideradas

- **Exigir domínio desde o início:** recomendado, mas depende de uma decisão que o responsável adiou.
- **Só IP, em definitivo:** qualquer troca de IP obriga a reconfigurar todos os sites.

## Consequências

- **Risco:** se os sites forem configurados com o IP e o hub precisar mudar de IP (perda da conta Oracle, troca de provedor), será preciso gerar e colar um novo script em **cada** Mikrotik, justamente em um momento de crise. Com 2 ou 3 sites-piloto isso é tolerável; com 50, não.
- Mudar o `public_endpoint` marca todos os sites e dispositivos como "script desatualizado" ou "configuração desatualizada" (specs 005 e 006).
- No modo `proprio`, cada navegador precisa instalar o certificado da autoridade interna, ou conviver com o aviso.
- **Gatilho de revisão:** antes de passar do piloto. A recomendação é adotar um subdomínio (por exemplo, `vpn.<domínio do provedor>`) apontando para o IP reservado. Ao decidir, validar no piloto como o RouterOS 7 se comporta quando o endereço do hub é um nome e o IP por trás dele muda. Esta ADR passa então a `aceita` ou é substituída.
