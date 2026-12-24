package core

import (
	"net/netip"
	"time"
)

// Inventory é a fotografia do cadastro em um instante: tudo o que a rede
// precisa ler do banco. O painel monta, a rede consome. As funções de rede que
// recebem um Inventory são puras: mesma entrada, mesma saída (spec 001,
// "estado desejado = f(banco, relógio)").
//
// Só entram entidades existentes. Sites e pessoas removidos ficam de fora;
// os IPs que eles liberaram aparecem em Quarantine.
type Inventory struct {
	Sites      []Site
	Networks   []SiteNetwork
	SiteGroups []SiteGroup
	Teams      []Team
	People     []Person
	Devices    []Device
	AllowedIPs []AllowedIP
	Quarantine []QuarantinedAddr
}

// QuarantinedAddr é um IP de túnel liberado que ainda não pode ser reutilizado
// (spec 003: 12 meses de espera).
type QuarantinedAddr struct {
	Addr  netip.Addr
	Until time.Time
}

// Peer é um par WireGuard no hub: a chave pública e os IPs permitidos, que são
// as únicas origens que o kernel aceita desse par (spec 003, "Pares no hub").
type Peer struct {
	PublicKey  PublicKey
	AllowedIPs []netip.Prefix
}

// Permission é um elemento do conjunto de permissões do firewall: a origem
// (IP de túnel de um dispositivo) pode alcançar o destino (bloco efetivo de uma
// rede de gerência ou IP de túnel de um Mikrotik, este como /32). Spec 004.
type Permission struct {
	Source      netip.Addr
	Destination netip.Prefix
}

// DesiredState é o estado que o hub deve ter, calculado a partir do Inventory
// e do relógio. O reconciliador aplica a diferença entre ele e o kernel
// (spec 003). A ordem dos elementos não tem significado.
type DesiredState struct {
	// Peers são os pares WireGuard, cada um com os seus IPs permitidos.
	Peers []Peer
	// Routes são os blocos efetivos roteados pela interface do hub.
	Routes []netip.Prefix
	// Permissions são os pares origem → rede liberados no encaminhamento.
	Permissions []Permission
	// AllowedSources é a lista de IPs autorizados a alcançar o painel e o
	// SSH pelo endereço público do hub (spec 004, "Entrada no hub").
	AllowedSources []netip.Prefix
	// AdminSources são os IPs de túnel dos dispositivos de pessoas com papel
	// Admin, que alcançam o SSH pelo IP do hub na VPN.
	AdminSources []netip.Addr
}

// Ruleset é o texto completo de um conjunto de regras nftables, gerado por
// função pura a partir do DesiredState e carregado de forma atômica
// (spec 004). Nunca é montado com texto vindo de usuário.
type Ruleset string

// SiteAccess explica por que uma pessoa alcança um site: pela equipe dela e
// pelos grupos, dentre os da equipe, que contêm o site (spec 004, RF-08).
type SiteAccess struct {
	SiteID       SiteID
	TeamID       TeamID
	SiteGroupIDs []SiteGroupID
}

// HubParams são os dados do hub que vão para o script de um site e para a
// configuração de um dispositivo. Vêm da configuração e da chave do hub.
type HubParams struct {
	PublicKey PublicKey
	// PublicHost é o nome ou IP público do hub (ADR 0007).
	PublicHost string
	ListenPort uint16
	// Address é o IP do hub na VPN.
	Address netip.Addr
	// Supernet é a super-rede da VPN.
	Supernet netip.Prefix
	MTU      int
}

// SiteScriptInput é a entrada do gerador do script RouterOS (spec 005).
type SiteScriptInput struct {
	// SiteName vai só em comentário, depois de convertido para ASCII seguro
	// pelo gerador.
	SiteName string
	// PrivateKey é a chave recém-gerada do site. Não é guardada em lugar
	// nenhum (ADR 0005).
	PrivateKey PrivateKey
	TunnelAddr netip.Addr
	Networks   []SiteNetwork
	// MasqueradeSource: ver Site.MasqueradeSource.
	MasqueradeSource bool
	Hub              HubParams
}

// DeviceConfigInput é a entrada do gerador da configuração de dispositivo
// (spec 006).
type DeviceConfigInput struct {
	// PrivateKey é a chave recém-gerada do dispositivo. Com a chave vazia, o
	// gerador produz a "configuração sem chave": tudo igual, com um marcador
	// na linha da chave privada (spec 006, RF-08).
	PrivateKey PrivateKey
	TunnelAddr netip.Addr
	// Destinations são os destinos que o dispositivo alcança (IP de túnel e
	// blocos efetivos dos sites permitidos). O gerador acrescenta o IP do hub
	// e agrega os blocos.
	Destinations []netip.Prefix
	Hub          HubParams
}
