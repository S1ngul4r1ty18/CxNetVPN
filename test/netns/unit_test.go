//go:build linux && netns

package netns

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/S1ngul4r1ty18/CxNetVPN/internal/core"
)

// Os testes deste arquivo não exigem privilégio.

func TestParseNamespacesKeepsOnlyOwnPrefix(t *testing.T) {
	out := "cxt-site1 (id: 3)\nproducao\ncxt-hub\n\nxcxt-outro (id: 1)\ncxtsemhifen\n"
	want := []string{"cxt-hub", "cxt-site1"}
	if got := parseNamespaces(out); !slices.Equal(got, want) {
		t.Errorf("parseNamespaces = %v, esperado %v", got, want)
	}
	if got := parseNamespaces(""); len(got) != 0 {
		t.Errorf("sem namespaces: got %v", got)
	}
}

func TestCheckInterfaceName(t *testing.T) {
	for _, name := range []string{"cxt-wg0", "cxt-12345678901"} {
		if err := checkInterfaceName(name); err != nil {
			t.Errorf("%q deveria ser aceito: %v", name, err)
		}
	}
	for _, name := range []string{"", "cxt-", "eth0", "wg-cxt-", "cxt-123456789012", "cxt-a b", "cxt-a;b", "cxt-a\n"} {
		if err := checkInterfaceName(name); err == nil {
			t.Errorf("%q deveria ser recusado", name)
		}
	}
}

func TestAddressPlan(t *testing.T) {
	repeated := netip.MustParsePrefix("10.254.200.0/30")
	plan, err := newAddressPlan(Options{
		Sites: 3, Devices: 2,
		ManagementNetworks: []netip.Prefix{repeated, repeated},
	})
	if err != nil {
		t.Fatalf("newAddressPlan: %v", err)
	}

	got := []string{
		plan.hub.node.String(), plan.hub.gateway.String(),
		plan.sites[0].wan.node.String(), plan.sites[1].wan.node.String(),
		plan.sites[0].gateway.String(), plan.sites[0].equipment.String(),
		plan.sites[1].management.String(), plan.sites[2].management.String(),
		plan.devices[1].prefix.String(), plan.devices[1].node.String(),
	}
	want := []string{
		"192.0.2.2", "192.0.2.1",
		"198.51.100.2", "198.51.100.6",
		"10.254.200.1", "10.254.200.2",
		"10.254.200.0/30", "10.254.3.0/24",
		"203.0.113.4/30", "203.0.113.6",
	}
	if !slices.Equal(got, want) {
		t.Errorf("plano:\n%v\nesperado:\n%v", got, want)
	}
}

func TestAddressPlanAtLimitStaysInsideAllowedBlocks(t *testing.T) {
	plan, err := newAddressPlan(Options{Sites: maxNodes, Devices: maxNodes})
	if err != nil {
		t.Fatalf("newAddressPlan: %v", err)
	}
	seen := map[netip.Prefix]bool{plan.hub.prefix: true}
	check := func(p netip.Prefix) {
		t.Helper()
		if err := checkAllowed(p); err != nil {
			t.Error(err)
		}
		if seen[p] {
			t.Errorf("bloco repetido: %v", p)
		}
		seen[p] = true
	}
	for _, s := range plan.sites {
		check(s.wan.prefix)
		check(s.management)
	}
	for _, d := range plan.devices {
		check(d.prefix)
	}
}

func TestAddressPlanRejects(t *testing.T) {
	network := func(s string) []netip.Prefix { return []netip.Prefix{netip.MustParsePrefix(s)} }
	cases := map[string]Options{
		"sites demais":           {Sites: maxNodes + 1},
		"sites negativos":        {Sites: -1},
		"dispositivos demais":    {Devices: maxNodes + 1},
		"mais redes que sites":   {ManagementNetworks: network("10.254.1.0/24")},
		"fora do bloco":          {Sites: 1, ManagementNetworks: network("10.1.0.0/24")},
		"IPv6":                   {Sites: 1, ManagementNetworks: network("2001:db8::/32")},
		"prefixo longo":          {Sites: 1, ManagementNetworks: network("10.254.1.0/31")},
		"maior que o bloco":      {Sites: 1, ManagementNetworks: network("10.254.0.0/15")},
		"endereço de host":       {Sites: 1, ManagementNetworks: network("10.254.1.5/24")},
		"prefixo não preenchido": {Sites: 1, ManagementNetworks: []netip.Prefix{{}}},
	}
	for name, opts := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := newAddressPlan(opts); err == nil {
				t.Error("esperado erro")
			}
		})
	}
}

func TestCheckAllowed(t *testing.T) {
	for _, s := range []string{"192.0.2.2/30", "10.255.0.1/16", "10.254.7.1/24", "203.0.113.9/32"} {
		if err := checkAllowed(netip.MustParsePrefix(s)); err != nil {
			t.Error(err)
		}
	}
	for _, s := range []string{"10.0.0.1/8", "192.168.88.1/24", "10.255.0.1/15", "0.0.0.0/0", "::1/128"} {
		if err := checkAllowed(netip.MustParsePrefix(s)); err == nil {
			t.Errorf("%s deveria ser recusado", s)
		}
	}
	if err := checkAllowed(netip.Prefix{}); err == nil {
		t.Error("prefixo não preenchido deveria ser recusado")
	}
}

func TestParseHandshake(t *testing.T) {
	never, recent, missing := core.PublicKey{1}, core.PublicKey{2}, core.PublicKey{3}
	out := fmt.Sprintf("%v\t0\n%v\t1700000000\n", never, recent)

	if at, err := parseHandshake(out, never); err != nil || !at.IsZero() {
		t.Errorf("par sem handshake: got %v, %v", at, err)
	}
	if at, err := parseHandshake(out, recent); err != nil || !at.Equal(time.Unix(1700000000, 0)) {
		t.Errorf("par com handshake: got %v, %v", at, err)
	}
	if _, err := parseHandshake(out, missing); err == nil {
		t.Error("par inexistente deveria dar erro")
	}
	if _, err := parseHandshake(never.String()+"\tx\n", never); err == nil {
		t.Error("instante inválido deveria dar erro")
	}
}

func TestGenerateKeyIsFreshAndHidden(t *testing.T) {
	privateA, publicA, err := generateKey()
	if err != nil {
		t.Fatal(err)
	}
	_, publicB, err := generateKey()
	if err != nil {
		t.Fatal(err)
	}
	if publicA.IsZero() || publicA == publicB {
		t.Error("cada chamada deveria gerar uma chave nova")
	}
	if strings.Contains(fmt.Sprintf("%v %+v %#v", privateA, privateA, privateA), privateA.Reveal()) {
		t.Error("a chave privada apareceu formatada")
	}
}

func TestRunErrorOmitsStdin(t *testing.T) {
	const input = "conteudo-que-nao-pode-aparecer"
	_, err := run(t.Context(), strings.NewReader(input), "false")
	if err == nil {
		t.Fatal("esperado erro")
	}
	if strings.Contains(err.Error(), input) {
		t.Error("a entrada padrão apareceu no erro")
	}
}

// Usa a trava de verdade; por isso espera a vez como qualquer outro.
func TestLockExcludesSecondHolder(t *testing.T) {
	first, err := acquireLock(t.Context(), t.Logf)
	if err != nil {
		t.Fatalf("primeira trava: %v", err)
	}
	defer func() { _ = first.Close() }()

	ctx, cancel := context.WithTimeout(t.Context(), 3*lockRetryInterval)
	defer cancel()
	if second, err := acquireLock(ctx, t.Logf); !errors.Is(err, context.DeadlineExceeded) {
		if err == nil {
			_ = second.Close()
		}
		t.Errorf("segunda trava deveria esperar até o prazo; err = %v", err)
	}
}
