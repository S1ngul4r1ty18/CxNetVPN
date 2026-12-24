//go:build linux && netns

package netns

import (
	"fmt"
	"net/netip"
)

// Blocos que a rede simulada pode usar (spec 011, RF-17): os de documentação,
// para a "internet", e os padrões da VPN (spec 003).
var (
	hubWANBlock    = netip.MustParsePrefix("192.0.2.0/24")
	siteWANBlock   = netip.MustParsePrefix("198.51.100.0/24")
	deviceWANBlock = netip.MustParsePrefix("203.0.113.0/24")

	vpnSupernet     = netip.MustParsePrefix("10.255.0.0/16")
	managementBlock = netip.MustParsePrefix("10.254.0.0/16")

	allowedBlocks = []netip.Prefix{hubWANBlock, siteWANBlock, deviceWANBlock, vpnSupernet, managementBlock}
)

const (
	// wanBits é o prefixo de cada ligação com a "internet".
	wanBits = 30
	// maxNodes é quantas ligações /30 cabem no /24 de cada tipo de nó.
	maxNodes = 64
	// minManagementBits e maxManagementBits são os da spec 003, RF-06.
	minManagementBits = 16
	maxManagementBits = 30
)

// wanLink é a ligação de um nó com a "internet".
type wanLink struct {
	prefix  netip.Prefix
	gateway netip.Addr
	node    netip.Addr
}

type sitePlan struct {
	wan        wanLink
	management netip.Prefix
	gateway    netip.Addr
	equipment  netip.Addr
}

// addressPlan são todos os endereços de uma rede simulada.
type addressPlan struct {
	hub     wanLink
	sites   []sitePlan
	devices []wanLink
}

func newAddressPlan(opts Options) (addressPlan, error) {
	if opts.Sites < 0 || opts.Sites > maxNodes || opts.Devices < 0 || opts.Devices > maxNodes {
		return addressPlan{}, fmt.Errorf("sites (%d) e dispositivos (%d) devem ficar entre 0 e %d",
			opts.Sites, opts.Devices, maxNodes)
	}
	if len(opts.ManagementNetworks) > opts.Sites {
		return addressPlan{}, fmt.Errorf("%d redes de gerência para %d sites",
			len(opts.ManagementNetworks), opts.Sites)
	}

	plan := addressPlan{hub: wanLinkAt(hubWANBlock, 0)}
	for i := range opts.Sites {
		management := netip.PrefixFrom(addOffset(managementBlock.Addr(), (i+1)<<8), 24)
		if i < len(opts.ManagementNetworks) {
			management = opts.ManagementNetworks[i]
			if err := validateManagementNetwork(management); err != nil {
				return addressPlan{}, err
			}
		}
		gateway := management.Addr().Next()
		plan.sites = append(plan.sites, sitePlan{
			wan:        wanLinkAt(siteWANBlock, i),
			management: management,
			gateway:    gateway,
			equipment:  gateway.Next(),
		})
	}
	for i := range opts.Devices {
		plan.devices = append(plan.devices, wanLinkAt(deviceWANBlock, i))
	}
	return plan, nil
}

func validateManagementNetwork(p netip.Prefix) error {
	if !p.IsValid() || p != p.Masked() || p.Bits() < minManagementBits || p.Bits() > maxManagementBits ||
		!managementBlock.Contains(p.Addr()) {
		return fmt.Errorf("rede de gerência %v deve ser um bloco de /%d a /%d dentro de %v",
			p, minManagementBits, maxManagementBits, managementBlock)
	}
	return nil
}

// wanLinkAt devolve a ligação de número i dentro do bloco.
func wanLinkAt(block netip.Prefix, i int) wanLink {
	base := addOffset(block.Addr(), i<<(32-wanBits))
	return wanLink{
		prefix:  netip.PrefixFrom(base, wanBits),
		gateway: base.Next(),
		node:    base.Next().Next(),
	}
}

// addOffset soma um deslocamento menor que 65536 a um endereço IPv4.
func addOffset(addr netip.Addr, offset int) netip.Addr {
	b := addr.As4()
	sum := int(b[2])<<8 + int(b[3]) + offset
	b[2], b[3] = byte(sum>>8&0xff), byte(sum&0xff)
	return netip.AddrFrom4(b)
}

// checkAllowed recusa endereço fora dos blocos permitidos.
func checkAllowed(p netip.Prefix) error {
	for _, block := range allowedBlocks {
		if p.IsValid() && block.Contains(p.Addr()) && p.Bits() >= block.Bits() {
			return nil
		}
	}
	return fmt.Errorf("%v está fora dos blocos permitidos na rede simulada %v", p, allowedBlocks)
}
