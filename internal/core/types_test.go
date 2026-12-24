package core

import (
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"testing"
	"time"
)

func TestSiteNetworkEffective(t *testing.T) {
	realPrefix := netip.MustParsePrefix("192.0.2.0/24")
	assigned := netip.MustParsePrefix("198.51.100.0/24")

	cases := []struct {
		name string
		net  SiteNetwork
		want netip.Prefix
	}{
		{
			name: "direto usa o bloco real",
			net:  SiteNetwork{Real: realPrefix, Mode: NetworkModeDirect},
			want: realPrefix,
		},
		{
			name: "traduzido usa o bloco atribuído",
			net:  SiteNetwork{Real: realPrefix, Mode: NetworkModeTranslated, Assigned: assigned},
			want: assigned,
		},
		{
			name: "direto ignora um bloco atribuído que tenha sobrado",
			net:  SiteNetwork{Real: realPrefix, Mode: NetworkModeDirect, Assigned: assigned},
			want: realPrefix,
		},
		{
			name: "modo vazio não tem bloco efetivo",
			net:  SiteNetwork{Real: realPrefix, Assigned: assigned},
			want: netip.Prefix{},
		},
		{
			name: "modo desconhecido não tem bloco efetivo",
			net:  SiteNetwork{Real: realPrefix, Mode: "traduzido", Assigned: assigned},
			want: netip.Prefix{},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := tc.net.Effective()
			if got != tc.want {
				t.Errorf("Effective() = %v, esperado %v", got, tc.want)
			}
			if got.IsValid() != tc.want.IsValid() {
				t.Errorf("Effective().IsValid() = %v, esperado %v", got.IsValid(), tc.want.IsValid())
			}
		})
	}
}

func TestPersonExpired(t *testing.T) {
	expiry := time.Date(2030, 1, 15, 12, 0, 0, 0, time.UTC)

	cases := []struct {
		name      string
		expiresAt time.Time
		now       time.Time
		want      bool
	}{
		{"sem validade nunca vence", time.Time{}, expiry.AddDate(50, 0, 0), false},
		{"um segundo antes ainda vale", expiry, expiry.Add(-time.Second), false},
		{"no instante exato já venceu", expiry, expiry, true},
		{"depois venceu", expiry, expiry.Add(time.Second), true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := Person{ExpiresAt: tc.expiresAt}
			if got := p.Expired(tc.now); got != tc.want {
				t.Errorf("Expired() = %v, esperado %v", got, tc.want)
			}
		})
	}
}

func TestPeerRef(t *testing.T) {
	site := SitePeer("01SITE")
	device := DevicePeer("01SITE")

	if site.Kind != PeerKindSite || site.ID != "01SITE" {
		t.Errorf("SitePeer = %+v", site)
	}
	if device.Kind != PeerKindDevice || device.ID != "01SITE" {
		t.Errorf("DevicePeer = %+v", device)
	}
	// Mesmo identificador, tipos diferentes: não podem se confundir como chave.
	if site == device {
		t.Error("par de site e par de dispositivo com o mesmo identificador ficaram iguais")
	}
}

func TestNetworkConflictError(t *testing.T) {
	withSite := &NetworkConflictError{
		Prefix:        netip.MustParsePrefix("192.0.2.0/24"),
		ConflictsWith: netip.MustParsePrefix("192.0.2.0/25"),
		SiteID:        "01SITE",
	}
	reserved := &NetworkConflictError{
		Prefix:        netip.MustParsePrefix("198.51.100.0/24"),
		ConflictsWith: netip.MustParsePrefix("198.51.100.0/24"),
	}

	for _, want := range []string{"192.0.2.0/24", "192.0.2.0/25", "01SITE"} {
		if !strings.Contains(withSite.Error(), want) {
			t.Errorf("mensagem %q não cita %q", withSite.Error(), want)
		}
	}
	if !strings.Contains(reserved.Error(), "reservado") {
		t.Errorf("mensagem %q não diz que o bloco é reservado", reserved.Error())
	}

	// O painel precisa recuperar os campos mesmo com o erro embrulhado.
	wrapped := fmt.Errorf("cadastro recusado: %w", withSite)
	var conflict *NetworkConflictError
	if !errors.As(wrapped, &conflict) {
		t.Fatal("errors.As não encontrou NetworkConflictError no erro embrulhado")
	}
	if conflict.SiteID != "01SITE" {
		t.Errorf("SiteID = %q, esperado 01SITE", conflict.SiteID)
	}
}
