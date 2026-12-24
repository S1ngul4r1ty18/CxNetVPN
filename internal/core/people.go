package core

import (
	"net/netip"
	"time"
)

// Team é um agrupamento de pessoas. O acesso à VPN vem da equipe: ela alcança
// os sites dos grupos listados em SiteGroupIDs (spec 004, RF-01).
type Team struct {
	ID           TeamID
	Name         string
	Description  string
	SiteGroupIDs []SiteGroupID
}

// PersonState é o estado de uma pessoa (spec 006, RF-03). "Vencida" não é
// estado: é derivado da validade (ver Person.Expired).
type PersonState string

const (
	PersonStateActive    PersonState = "active"
	PersonStateSuspended PersonState = "suspended"
)

// Role é o papel de uma pessoa no painel (spec 007, RF-20).
type Role string

const (
	// RoleNone: usa a VPN, mas não entra no painel.
	RoleNone     Role = "none"
	RoleOperator Role = "operator"
	RoleAdmin    Role = "admin"
)

// Person é quem usa a VPN. Pertence a exatamente uma equipe. As credenciais do
// painel (resumo da senha, segredo do TOTP) não fazem parte deste tipo: ficam
// restritas ao pacote de autenticação.
type Person struct {
	ID     PersonID
	Name   string
	Email  string
	TeamID TeamID
	State  PersonState
	// ExpiresAt é a validade do acesso à VPN. Zero = sem validade.
	ExpiresAt time.Time
	Role      Role
	Note      string
}

// Expired informa se a validade da pessoa está vencida em now. No instante
// exato da validade o acesso já não vale. A validade afeta só a VPN, não o
// login no painel (spec 006).
func (p Person) Expired(now time.Time) bool {
	return !p.ExpiresAt.IsZero() && !now.Before(p.ExpiresAt)
}

// DeviceState é o estado de um dispositivo (spec 006, RF-04). Revogar é
// definitivo.
type DeviceState string

const (
	DeviceStateActive  DeviceState = "active"
	DeviceStateRevoked DeviceState = "revoked"
)

// Device é um aparelho de uma pessoa, com chave pública e IP de túnel próprios.
type Device struct {
	ID         DeviceID
	PersonID   PersonID
	Name       string
	PublicKey  PublicKey
	TunnelAddr netip.Addr
	State      DeviceState
	// ConfigOutdated: as permissões cresceram depois da entrega da
	// configuração (spec 006, RF-09).
	ConfigOutdated bool
	// RevokedAt é quando foi revogado. Zero = não revogado.
	RevokedAt time.Time
}

// AllowedIP é uma origem autorizada a alcançar o painel e o SSH pelo endereço
// público do hub (ADR 0006). Não confundir com os IPs permitidos de um par
// WireGuard, que ficam em Peer.AllowedIPs.
type AllowedIP struct {
	ID AllowedIPID
	// Prefix é o endereço ou bloco autorizado. Um endereço isolado é um /32.
	Prefix      netip.Prefix
	Description string
}

// Session é um login ativo no painel (spec 007, RF-15 a RF-18). O valor do
// cookie não faz parte do tipo: o banco guarda só o resumo dele.
type Session struct {
	ID         SessionID
	PersonID   PersonID
	CreatedAt  time.Time
	LastSeenAt time.Time
	SourceIP   netip.Addr
	UserAgent  string
	// PasswordConfirmedAt é a última confirmação de senha, usada pelas ações
	// sensíveis (spec 007, RF-14).
	PasswordConfirmedAt time.Time
}
