package core

import (
	"errors"
	"fmt"
	"net/netip"
)

// Erros que atravessam a fronteira entre rede e painel. Quem recebe compara
// com errors.Is ou errors.As; a mensagem mostrada na tela é do painel.
var (
	// ErrPoolExhausted: não há endereço ou bloco livre no bloco pedido.
	ErrPoolExhausted = errors.New("bloco de endereços esgotado")
	// ErrInvalidCredentials: login recusado, sem dizer o motivo. Não é usado
	// para falha de infraestrutura.
	ErrInvalidCredentials = errors.New("credenciais inválidas")
	// ErrNoSession: token desconhecido ou sessão expirada.
	ErrNoSession = errors.New("sessão inexistente ou expirada")
	// ErrForbidden: a pessoa não tem o papel exigido.
	ErrForbidden = errors.New("acesso negado")
)

// NetworkConflictError informa que o bloco de uma rede de gerência se sobrepõe
// a um bloco já ocupado (spec 003, RF-05). O painel usa os campos para apontar
// o conflito e oferecer o modo traduzido.
type NetworkConflictError struct {
	// Prefix é o bloco recusado.
	Prefix netip.Prefix
	// ConflictsWith é o bloco já ocupado com que ele se sobrepõe.
	ConflictsWith netip.Prefix
	// SiteID é o site dono do bloco ocupado. Vazio quando o conflito é com um
	// bloco reservado da VPN.
	SiteID SiteID
}

func (e *NetworkConflictError) Error() string {
	if e.SiteID == "" {
		return fmt.Sprintf("o bloco %s se sobrepõe ao bloco reservado %s", e.Prefix, e.ConflictsWith)
	}
	return fmt.Sprintf("o bloco %s se sobrepõe ao bloco %s do site %s", e.Prefix, e.ConflictsWith, e.SiteID)
}
