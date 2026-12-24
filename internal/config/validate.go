package config

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	// Limites de sessão da spec 007 (RF-17). A configuração pode encurtá-los,
	// nunca alongá-los.
	maxSessionIdle = 12 * time.Hour
	maxSessionLife = 7 * 24 * time.Hour
	minSession     = time.Minute

	minOfflineAfter = time.Minute
	maxOfflineAfter = 24 * time.Hour

	// Abaixo de 1280 o cliente WireGuard do Windows não sobe a interface;
	// acima de 1500 não cabe no quadro Ethernet.
	minMTU = 1280
	maxMTU = 1500

	maxDisplayNameLength = 60
)

var (
	// O nome da interface entra nas regras do firewall. O kernel aceita até 15
	// caracteres.
	interfacePattern = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,14}$`)
	hostLabelPattern = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?$`)
	digitsPattern    = regexp.MustCompile(`^[0-9]+$`)
	// Só o formato da chave X25519; a soma de verificação fica com a
	// biblioteca age, no pacote de backup.
	ageRecipientPattern = regexp.MustCompile(`^age1[02-9ac-hj-np-z]{58}$`)
)

// problems acumula erros de validação.
type problems []error

func (p *problems) add(field, format string, args ...any) {
	*p = append(*p, fieldError(field, fmt.Sprintf(format, args...)))
}

func (c *Config) normalizeAndValidate(baseDir string) error {
	var p problems
	c.VPN.validate(&p)
	c.Web.normalizeAndValidate(&p)

	if d := c.Alerts.OfflineAfter; d < minOfflineAfter || d > maxOfflineAfter {
		p.add("alerts.offline_after", "deve estar entre 1m e 24h")
	}
	if r := c.Backup.AgeRecipient; r != "" && !ageRecipientPattern.MatchString(r) {
		p.add("backup.age_recipient", "deve ser a chave pública do age, que começa por age1; a chave de leitura (AGE-SECRET-KEY) nunca fica no hub")
	}

	c.Paths.normalizeAndValidate(&p, baseDir)
	return errors.Join(p...)
}

func (v *VPN) validate(p *problems) {
	if !interfacePattern.MatchString(v.Interface) {
		p.add("vpn.interface", "use até 15 caracteres entre letras minúsculas, dígitos, hífen e sublinhado, começando por letra")
	}
	if v.MTU < minMTU || v.MTU > maxMTU {
		p.add("vpn.mtu", "deve estar entre %d e %d", minMTU, maxMTU)
	}
	switch {
	case v.PublicEndpoint == "":
		p.add("vpn.public_endpoint", "obrigatório: informe o nome ou IP público do hub")
	case !validHost(v.PublicEndpoint):
		p.add("vpn.public_endpoint", "deve ser um endereço IP ou nome de host, sem porta (a porta é vpn.listen_port)")
	}
	v.validateAddressPlan(p)
}

// validateAddressPlan confere o plano de endereços (spec 003): os blocos de
// sites e de dispositivos dividem a super-rede sem se sobrepor, e o de tradução
// fica fora dela.
func (v *VPN) validateAddressPlan(p *problems) {
	type pool struct {
		field  string
		prefix netip.Prefix
	}
	pools := make([]pool, 0, len(v.SitePool)+1)
	for _, prefix := range v.SitePool {
		pools = append(pools, pool{"vpn.site_pool", prefix})
	}
	pools = append(pools, pool{"vpn.device_pool", v.DevicePool})

	for i, a := range pools {
		if !contains(v.Supernet, a.prefix) {
			p.add(a.field, "o bloco %s deve ficar dentro de vpn.supernet (%s)", a.prefix, v.Supernet)
		}
		if a.prefix.Contains(v.HubAddress) {
			p.add("vpn.hub_address", "o endereço %s não pode estar em %s (%s)", v.HubAddress, a.field, a.prefix)
		}
		for _, b := range pools[i+1:] {
			if a.prefix.Overlaps(b.prefix) {
				p.add(b.field, "o bloco %s se sobrepõe ao bloco %s de %s", b.prefix, a.prefix, a.field)
			}
		}
	}

	if v.NATPool.Overlaps(v.Supernet) {
		p.add("vpn.nat_pool", "o bloco %s se sobrepõe ao bloco %s de vpn.supernet", v.NATPool, v.Supernet)
	}
	if !v.Supernet.Contains(v.HubAddress) || v.HubAddress == v.Supernet.Addr() || !v.Supernet.Contains(v.HubAddress.Next()) {
		p.add("vpn.hub_address", "o endereço %s deve ser um endereço utilizável de vpn.supernet (%s)", v.HubAddress, v.Supernet)
	}
}

// contains informa se inner está inteiro dentro de outer.
func contains(outer, inner netip.Prefix) bool {
	return outer.Bits() <= inner.Bits() && outer.Contains(inner.Addr())
}

func (w *Web) normalizeAndValidate(p *problems) {
	if w.TLSMode != TLSModeACME && w.TLSMode != TLSModeOwn {
		p.add("web.tls_mode", "deve ser %q ou %q", TLSModeACME, TLSModeOwn)
	}
	switch {
	case w.Domain == "" && w.TLSMode == TLSModeACME:
		p.add("web.domain", "obrigatório quando web.tls_mode é %q", TLSModeACME)
	case w.Domain != "" && !validHostname(w.Domain):
		p.add("web.domain", "deve ser um nome de domínio, sem esquema, porta ou caminho")
	}
	if !validListen(w.Listen) {
		p.add("web.listen", `deve ter o formato "endereço:porta" ou ":porta", com IP e porta de 1 a 65535`)
	}

	if w.SessionIdle < minSession || w.SessionIdle > maxSessionIdle {
		p.add("web.session_idle", "deve estar entre 1m e 12h")
	}
	if w.SessionMax < minSession || w.SessionMax > maxSessionLife {
		p.add("web.session_max", "deve estar entre 1m e 168h (7 dias)")
	}
	if w.SessionIdle > w.SessionMax {
		p.add("web.session_idle", "não pode ser maior que web.session_max")
	}

	// Só o espaço comum é cortado: quebra de linha ou tabulação, mesmo na
	// ponta, é erro (spec 007, RF-33).
	w.DisplayName = strings.Trim(w.DisplayName, " ")
	if w.DisplayName == "" {
		w.DisplayName = DefaultDisplayName
	}
	if utf8.RuneCountInString(w.DisplayName) > maxDisplayNameLength {
		p.add("web.display_name", "deve ter no máximo %d caracteres", maxDisplayNameLength)
	}
	if strings.ContainsFunc(w.DisplayName, func(r rune) bool { return !unicode.IsPrint(r) }) {
		p.add("web.display_name", "só aceita caracteres imprimíveis: sem quebra de linha, tabulação ou caractere invisível")
	}
}

func (paths *Paths) normalizeAndValidate(p *problems, baseDir string) {
	owner := map[string]string{}
	for _, f := range paths.fields() {
		field := "paths." + f.key
		if *f.value == "" || strings.ContainsFunc(*f.value, unicode.IsControl) {
			p.add(field, "deve ser um caminho não vazio e sem caractere de controle")
			continue
		}
		if !filepath.IsAbs(*f.value) {
			*f.value = filepath.Join(baseDir, *f.value)
		}
		*f.value = filepath.Clean(*f.value)
		// Dois campos no mesmo arquivo fariam um segredo apagar o outro.
		if other, taken := owner[*f.value]; taken {
			p.add(field, "aponta para o mesmo caminho de %s", other)
			continue
		}
		owner[*f.value] = field
	}
}

// validHost aceita um IP ou nome de host. O valor vai para o script RouterOS e
// para a configuração de dispositivo fora de comentário (ameaça A7).
func validHost(s string) bool {
	if addr, err := netip.ParseAddr(s); err == nil {
		// A zona de um IPv6 ("fe80::1%...") aceita qualquer texto.
		return addr.Zone() == "" && !addr.IsUnspecified()
	}
	return validHostname(s)
}

// validHostname aceita um nome de host só com letras ASCII, dígitos, hífen e
// ponto.
func validHostname(s string) bool {
	if len(s) > 253 {
		return false
	}
	labels := strings.Split(s, ".")
	for _, label := range labels {
		if !hostLabelPattern.MatchString(label) {
			return false
		}
	}
	// Nenhum domínio termina em rótulo numérico: é um IPv4 digitado errado.
	return !digitsPattern.MatchString(labels[len(labels)-1])
}

func validListen(s string) bool {
	host, port, err := net.SplitHostPort(s)
	if err != nil || !digitsPattern.MatchString(port) {
		return false
	}
	if n, err := strconv.ParseUint(port, 10, 16); err != nil || n == 0 {
		return false
	}
	if host == "" {
		return true
	}
	addr, err := netip.ParseAddr(host)
	return err == nil && addr.Zone() == ""
}
