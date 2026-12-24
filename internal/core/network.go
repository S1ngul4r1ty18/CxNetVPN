package core

import (
	"context"
	"net/netip"
	"time"
)

// As interfaces deste arquivo são implementadas pelos pacotes de rede.

// Allocator atribui endereços e detecta conflitos (spec 003). É puro: recebe o
// cadastro atual e devolve a escolha; gravar o resultado é de quem chama.
type Allocator interface {
	// SiteAddr devolve um IP de túnel livre do bloco de sites, fora de uso e
	// fora da quarentena em now. Devolve ErrPoolExhausted se não houver.
	SiteAddr(inv Inventory, now time.Time) (netip.Addr, error)
	// DeviceAddr faz o mesmo no bloco de dispositivos.
	DeviceAddr(inv Inventory, now time.Time) (netip.Addr, error)
	// AssignNetwork resolve uma rede de gerência nova. No modo direto, confere
	// se o bloco real não se sobrepõe a nenhum bloco efetivo nem a bloco
	// reservado da VPN, e devolve o prefixo zerado. No modo traduzido, devolve
	// um bloco livre do bloco de tradução, com o mesmo tamanho do real.
	// Conflito devolve *NetworkConflictError; falta de espaço, ErrPoolExhausted.
	AssignNetwork(inv Inventory, real netip.Prefix, mode NetworkMode) (assigned netip.Prefix, err error)
}

// TunnelController lê e altera os pares da interface WireGuard do hub
// (spec 003). Um par é identificado pela chave pública.
type TunnelController interface {
	// Peers devolve os pares configurados no kernel.
	Peers(ctx context.Context) ([]Peer, error)
	// SetPeer cria o par ou substitui os IPs permitidos de um par existente,
	// sem tocar nos demais.
	SetPeer(ctx context.Context, peer Peer) error
	// RemovePeer remove o par. Remover um par ausente não é erro.
	RemovePeer(ctx context.Context, key PublicKey) error
}

// RouteController lê e altera as rotas que saem pela interface do hub
// (spec 003). Não toca em rotas de outras interfaces.
type RouteController interface {
	Routes(ctx context.Context) ([]netip.Prefix, error)
	// AddRoute cria a rota. Criar uma rota que já existe não é erro.
	AddRoute(ctx context.Context, dst netip.Prefix) error
	// RemoveRoute remove a rota. Remover uma rota ausente não é erro.
	RemoveRoute(ctx context.Context, dst netip.Prefix) error
}

// FirewallController valida e carrega o conjunto de regras do hub (spec 004).
type FirewallController interface {
	// Validate confere o conjunto de regras sem carregá-lo.
	Validate(ctx context.Context, rules Ruleset) error
	// Apply carrega o conjunto inteiro em uma única transação. Em falha, as
	// regras anteriores continuam valendo.
	Apply(ctx context.Context, rules Ruleset) error
}

// PermissionResolver resolve o que cada dispositivo e cada pessoa alcança, pela
// regra da spec 004 (RF-02): dispositivo ativo, pessoa ativa e dentro da
// validade, equipe com acesso a um grupo que contém o site, site não
// desativado. É puro. Identificador desconhecido resulta em lista vazia.
type PermissionResolver interface {
	// DeviceDestinations devolve os destinos que o dispositivo alcança em now:
	// para cada site permitido, o IP de túnel do Mikrotik (/32) e os blocos
	// efetivos das redes de gerência.
	DeviceDestinations(inv Inventory, device DeviceID, now time.Time) []netip.Prefix
	// PersonAccess devolve os sites que a pessoa alcança em now e o caminho
	// (equipe e grupos) que dá o acesso.
	PersonAccess(inv Inventory, person PersonID, now time.Time) []SiteAccess
}

// ScriptGenerator gera o script RouterOS de um site (spec 005). O resultado
// contém a chave privada: não pode ir para log, banco nem auditoria.
//
// Chave privada vazia é erro: não existe script sem chave. É o contrário de
// ClientConfigGenerator, em que a chave vazia pede a configuração sem chave.
type ScriptGenerator interface {
	Generate(in SiteScriptInput) (string, error)
}

// ClientConfigGenerator gera a configuração WireGuard de um dispositivo, em
// texto e em QR code PNG (spec 006). Com a chave privada preenchida, o
// resultado contém segredo e não pode ir para log, banco nem auditoria. Na
// configuração sem chave, não há QR (qrPNG vem vazio).
type ClientConfigGenerator interface {
	Generate(in DeviceConfigInput) (text string, qrPNG []byte, err error)
}

// TunnelStateReader lê do kernel o estado de todos os pares (spec 008, RF-01).
type TunnelStateReader interface {
	PeerStates(ctx context.Context) ([]PeerState, error)
}

// Pinger faz o teste de alcance por ICMP a partir do hub (spec 008, RF-18).
// Quantidade de ecos, espera e paralelismo são da implementação. Devolve um
// resultado por alvo, na mesma ordem. Um alvo que não responde não é erro.
//
// Os alvos são sempre IPs de equipamentos lidos do cadastro por quem chama;
// nunca um endereço vindo da requisição (spec 008, RF-20).
type Pinger interface {
	Ping(ctx context.Context, targets []netip.Addr) ([]PingResult, error)
}
