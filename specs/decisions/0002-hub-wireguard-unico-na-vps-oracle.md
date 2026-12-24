# 0002 — Hub WireGuard único em VPS Oracle

Status: aceita
Data: 2026-12-24

## Contexto

Quando a fibra entre cidades rompe, a gerência do site isolado fica inacessível. Hoje a saída é manter um servidor VPN em cada cidade. O provedor dispõe de uma VPS Oracle Always Free (VM.Standard.E2.1.Micro: 1 OCPU, 1 GB de RAM, 0,48 Gbps), que fica fora da própria rede.

## Decisão

- Um único hub WireGuard, na VPS Oracle. Os Mikrotiks dos sites e os dispositivos das pessoas são clientes do hub (topologia em estrela).
- O hub fica fora da rede do provedor de propósito: continua alcançável quando a rede própria falha.
- Sem segundo hub no MVP. Em caso de perda, o hub é reconstruído a partir do backup em até 1 hora (RTO), com perda máxima de 24 horas de dados (RPO).
- O plano de endereços reserva espaço para um segundo hub no futuro.

## Alternativas consideradas

- **Dois hubs desde o início**, em provedores diferentes: mais resiliente, mas dobra a configuração de cada Mikrotik e exige sincronizar dados entre hubs. Adiado.
- **Manter um servidor VPN por cidade:** é o problema atual.
- **Aceitar o risco sem meta de recuperação:** descartado; a gerência fora da banda não pode ficar dias fora.
- **Outro protocolo (OpenVPN, SSTP, L2TP/IPsec):** WireGuard é nativo no RouterOS 7, leve e simples de operar; todos os Mikrotiks já estão na versão 7.

## Consequências

- O hub é ponto único de falha. Enquanto ele estiver fora, não há gerência pela VPN.
- **Risco da conta gratuita:** a Oracle pode recuperar instâncias gratuitas ociosas ou encerrar contas gratuitas. Mitigações: roteiro de reconstrução ensaiado a cada 3 meses; backup fora da VPS; endereço público do hub tratado como configuração; conferir, ao criar a VPS, a política vigente de recuperação de instâncias ociosas e as formas de evitá-la.
- A reconstrução só é transparente para os sites se a chave privada do hub for restaurada (ela está no backup cifrado) e o endereço público for mantido (ADR 0007).
- 1 GB de RAM impõe uma stack enxuta (ADR 0003).
- Gatilho para rever: indisponibilidade do hub acima do tolerável, perda da conta gratuita, ou crescimento além de 150 sites.
