package core

import (
	"net/netip"
	"time"
)

// SiteState é o estado de um site (spec 005, RF-10).
type SiteState string

const (
	// SiteStatePending: criado, ainda sem o primeiro handshake. Entra no
	// estado desejado normalmente (spec 003).
	SiteStatePending SiteState = "pending"
	// SiteStateActive: já conectou ao menos uma vez.
	SiteStateActive SiteState = "active"
	// SiteStateDisabled: desativado pelo Admin; fica fora do estado desejado.
	SiteStateDisabled SiteState = "disabled"
)

// Site é um PoP ou cidade com um Mikrotik de gerência ligado ao hub.
// Um site removido (remoção lógica) não aparece no Inventory.
type Site struct {
	ID          SiteID
	Name        string
	Description string
	Locality    string
	// Uplink descreve a saída independente do site (texto livre).
	Uplink string
	State  SiteState
	// TunnelAddr é o IP de túnel do Mikrotik.
	TunnelAddr netip.Addr
	PublicKey  PublicKey
	// MasqueradeSource: o Mikrotik troca a origem do tráfego vindo da VPN
	// pelo próprio endereço na rede de gerência (spec 005, RF-09).
	MasqueradeSource bool
	// ScriptOutdated: o cadastro mudou depois do último script gerado.
	ScriptOutdated bool
	// MaintenanceUntil: até quando o site não gera alertas. Zero = fora de
	// manutenção (spec 008, RF-17).
	MaintenanceUntil time.Time
}

// NetworkMode é a forma como o hub alcança uma rede de gerência (spec 003, RF-04).
type NetworkMode string

const (
	// NetworkModeDirect ("direto"): o hub roteia para o bloco real.
	NetworkModeDirect NetworkMode = "direct"
	// NetworkModeTranslated ("traduzido"): o hub roteia para um bloco único
	// atribuído pelo CxNetVPN, e o Mikrotik traduz 1:1 para o bloco real.
	NetworkModeTranslated NetworkMode = "translated"
)

// SiteNetwork é uma rede de gerência atrás do Mikrotik de um site.
type SiteNetwork struct {
	ID     SiteNetworkID
	SiteID SiteID
	// Real é o bloco como existe no site.
	Real netip.Prefix
	Mode NetworkMode
	// Assigned é o bloco único atribuído no modo traduzido, com o mesmo
	// tamanho de prefixo de Real. Fica zerado no modo direto.
	Assigned    netip.Prefix
	Description string
}

// Effective devolve o bloco efetivo: aquele que o hub roteia e que vale para
// conflito, permissão e configuração de dispositivo. É Real no modo direto e
// Assigned no modo traduzido.
//
// Com um modo desconhecido ou vazio, devolve o prefixo zerado (IsValid falso):
// na dúvida, a rede não é roteada nem liberada. Cair no bloco real faria o hub
// rotear o endereço real de uma rede que deveria ser traduzida.
func (n SiteNetwork) Effective() netip.Prefix {
	switch n.Mode {
	case NetworkModeDirect:
		return n.Real
	case NetworkModeTranslated:
		return n.Assigned
	default:
		return netip.Prefix{}
	}
}

// Equipment é um equipamento de gerência de um site, alvo do teste de alcance.
type Equipment struct {
	ID     EquipmentID
	SiteID SiteID
	Name   string
	// Addr é o IP real do equipamento, dentro de uma rede de gerência do site.
	// O IP pelo qual ele é alcançado na VPN é derivado da rede a que pertence.
	Addr netip.Addr
	// Kind é o tipo do equipamento (texto livre).
	Kind string
	Note string
}

// SiteGroup é um agrupamento de sites para permissão. Um site pode estar em
// vários grupos (spec 004, RF-01).
type SiteGroup struct {
	ID          SiteGroupID
	Name        string
	Description string
	SiteIDs     []SiteID
}
