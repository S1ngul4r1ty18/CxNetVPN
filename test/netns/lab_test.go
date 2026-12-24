//go:build linux && netns

package netns

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	// reachTimeout é folgado: quem alcança volta logo.
	reachTimeout = 15 * time.Second
	// blockedTimeout é gasto por inteiro em cada verificação de bloqueio.
	blockedTimeout = 2 * time.Second

	hubPort = 51820
)

var hubTunnelAddr = netip.MustParsePrefix("10.255.0.1/16")

// hostPrefix devolve a rede de um único endereço.
func hostPrefix(addr netip.Addr) netip.Prefix {
	return netip.PrefixFrom(addr, addr.BitLen())
}

// tunnelToHub liga um nó ao hub: o par no hub só pode usar os IPs de allowed; o
// nó manda pelo túnel o que for para via.
func tunnelToHub(hub *WireGuard, n *Node, addr netip.Addr, allowed, via []netip.Prefix) *WireGuard {
	wg := n.AddWireGuard(WireGuardConfig{Address: hostPrefix(addr)})
	hub.SetPeer(Peer{PublicKey: wg.PublicKey, AllowedIPs: allowed})
	wg.SetPeer(Peer{
		PublicKey:  hub.PublicKey,
		AllowedIPs: via,
		Endpoint:   netip.AddrPortFrom(hub.node.Addr, hubPort),
		Keepalive:  25 * time.Second,
	})
	for _, dst := range via {
		n.AddRoute(dst, wg.Interface)
	}
	return wg
}

func TestTunnelCarriesICMP(t *testing.T) {
	lab := New(t, Options{Devices: 1})
	device := lab.Devices[0]
	deviceAddr := netip.MustParseAddr("10.255.10.1")

	hubWG := lab.Hub.AddWireGuard(WireGuardConfig{Address: hubTunnelAddr, ListenPort: hubPort})
	if device.ReachesICMP(hubTunnelAddr.Addr(), blockedTimeout) {
		t.Fatal("o dispositivo alcançou o hub antes de existir túnel")
	}

	start := time.Now().Truncate(time.Second)
	deviceWG := tunnelToHub(hubWG, device, deviceAddr,
		[]netip.Prefix{hostPrefix(deviceAddr)}, []netip.Prefix{hostPrefix(hubTunnelAddr.Addr())})
	// O keepalive pode adiantar o handshake; o instante só é conferido depois
	// de haver tráfego.
	if !device.ReachesICMP(hubTunnelAddr.Addr(), reachTimeout) {
		t.Fatal("o dispositivo não alcança o hub pelo túnel")
	}
	if !lab.Hub.ReachesICMP(deviceAddr, reachTimeout) {
		t.Fatal("o hub não alcança o dispositivo pelo túnel")
	}

	for name, at := range map[string]time.Time{
		"hub":         hubWG.LastHandshake(deviceWG.PublicKey),
		"dispositivo": deviceWG.LastHandshake(hubWG.PublicKey),
	} {
		if at.Before(start) || at.After(time.Now()) {
			t.Errorf("último handshake visto pelo %s = %v, esperado a partir de %v", name, at, start)
		}
	}
}

func TestLastHandshakeIsZeroBeforeContact(t *testing.T) {
	lab := New(t, Options{})
	hubWG := lab.Hub.AddWireGuard(WireGuardConfig{Address: hubTunnelAddr, ListenPort: hubPort})
	_, public, err := generateKey()
	if err != nil {
		t.Fatal(err)
	}
	hubWG.SetPeer(Peer{PublicKey: public})
	if at := hubWG.LastHandshake(public); !at.IsZero() {
		t.Errorf("handshake = %v, esperado nenhum", at)
	}
}

// Critério da spec 003: um pacote com origem fora dos IPs permitidos do par é
// descartado pelo hub.
func TestPacketFromDisallowedSourceIsDropped(t *testing.T) {
	lab := New(t, Options{Devices: 1})
	device := lab.Devices[0]
	allowed := netip.MustParseAddr("10.255.10.1")
	spoofed := netip.MustParseAddr("10.255.10.99")
	hubAddr := hubTunnelAddr.Addr()

	hubWG := lab.Hub.AddWireGuard(WireGuardConfig{Address: hubTunnelAddr, ListenPort: hubPort})
	deviceWG := tunnelToHub(hubWG, device, allowed,
		[]netip.Prefix{hostPrefix(allowed)}, []netip.Prefix{hostPrefix(hubAddr)})
	device.AddAddress(deviceWG.Interface, hostPrefix(spoofed))

	if !device.ReachesICMPFrom(allowed, hubAddr, reachTimeout) {
		t.Fatal("a origem permitida não alcança o hub; o resto do teste não provaria nada")
	}
	before := receiveErrors(t, lab.Hub, hubWG.Interface)

	if device.ReachesICMPFrom(spoofed, hubAddr, blockedTimeout) {
		t.Error("o hub respondeu a uma origem fora dos IPs permitidos")
	}
	// A falta de resposta poderia vir só da volta, que o hub não saberia a que
	// par entregar. O contador prova que o pacote foi recusado na chegada.
	if after := receiveErrors(t, lab.Hub, hubWG.Interface); after <= before {
		t.Errorf("erros de recepção no hub: %d antes, %d depois; esperado aumento", before, after)
	}

	// Contraprova: com a origem permitida, o mesmo pacote passa.
	hubWG.SetPeer(Peer{
		PublicKey:  deviceWG.PublicKey,
		AllowedIPs: []netip.Prefix{hostPrefix(allowed), hostPrefix(spoofed)},
	})
	if !device.ReachesICMPFrom(spoofed, hubAddr, reachTimeout) {
		t.Error("depois de permitida, a origem deveria alcançar o hub")
	}
}

// receiveErrors lê o contador de erros de recepção da interface, em que o
// WireGuard conta os pacotes de origem não permitida.
func receiveErrors(t *testing.T, n *Node, iface string) uint64 {
	t.Helper()
	out, err := n.Run("ip", "-s", "-j", "link", "show", "dev", iface)
	if err != nil {
		t.Fatal(err)
	}
	var links []struct {
		Stats struct {
			RX struct {
				Errors uint64 `json:"errors"`
			} `json:"rx"`
		} `json:"stats64"`
	}
	if err := json.Unmarshal([]byte(out), &links); err != nil || len(links) != 1 {
		t.Fatalf("ler estatísticas de %s: %v (%d interfaces)", iface, err, len(links))
	}
	return links[0].Stats.RX.Errors
}

// Rede completa: dispositivo → hub → site → equipamento, com o firewall do hub
// decidindo. É a base dos testes de permissão da spec 004.
func TestDeviceReachesEquipmentThroughHub(t *testing.T) {
	lab := New(t, Options{Sites: 2, Devices: 1})
	device := lab.Devices[0]
	deviceAddr := netip.MustParseAddr("10.255.10.1")

	for i, site := range lab.Sites {
		if !site.Router.ReachesICMP(site.Equipment.Addr, reachTimeout) {
			t.Fatalf("o roteador do site %d não alcança o equipamento", i+1)
		}
		if device.ReachesICMP(site.Equipment.Addr, blockedTimeout) {
			t.Fatalf("a internet simulada leva à rede de gerência do site %d", i+1)
		}
	}

	hubWG := lab.Hub.AddWireGuard(WireGuardConfig{Address: hubTunnelAddr, ListenPort: hubPort})
	via := []netip.Prefix{hubTunnelAddr.Masked()}
	for i, site := range lab.Sites {
		addr := netip.AddrFrom4([4]byte{10, 255, 1, byte(i + 1)})
		tunnelToHub(hubWG, site.Router, addr,
			[]netip.Prefix{hostPrefix(addr), site.ManagementNetwork}, []netip.Prefix{hubTunnelAddr.Masked()})
		lab.Hub.AddRoute(site.ManagementNetwork, hubWG.Interface)
		via = append(via, site.ManagementNetwork)
	}
	tunnelToHub(hubWG, device, deviceAddr, []netip.Prefix{hostPrefix(deviceAddr)}, via)

	target := func(s *Site) netip.AddrPort { return netip.AddrPortFrom(s.Equipment.Addr, EquipmentPort) }
	for i, site := range lab.Sites {
		if !device.ReachesICMP(site.Equipment.Addr, reachTimeout) {
			t.Errorf("sem ICMP até o equipamento do site %d", i+1)
		}
		if !device.ReachesTCP(target(site), reachTimeout) {
			t.Errorf("sem TCP até o equipamento do site %d", i+1)
		}
	}

	conn, err := device.DialTCP(target(lab.Sites[0]), reachTimeout)
	if err != nil {
		t.Fatalf("abrir conexão: %v", err)
	}
	assertEcho(t, conn)

	// Só o primeiro site continua permitido.
	rules := fmt.Sprintf(`table inet cxt_test {
	chain forward {
		type filter hook forward priority 0; policy drop;
		ip saddr %v ip daddr %v accept
		ip saddr %v ip daddr %v accept
	}
}
`, deviceAddr, lab.Sites[0].ManagementNetwork, lab.Sites[0].ManagementNetwork, deviceAddr)
	if _, err := lab.Hub.RunInput(strings.NewReader(rules), "nft", "-f", "-"); err != nil {
		t.Fatal(err)
	}
	if !device.ReachesTCP(target(lab.Sites[0]), reachTimeout) {
		t.Error("o site permitido deixou de responder")
	}
	if device.ReachesTCP(target(lab.Sites[1]), blockedTimeout) {
		t.Error("TCP passou para o site bloqueado")
	}
	if device.ReachesICMP(lab.Sites[1].Equipment.Addr, blockedTimeout) {
		t.Error("ICMP passou para o site bloqueado")
	}
	assertEcho(t, conn)
}

func assertEcho(t *testing.T, conn net.Conn) {
	t.Helper()
	const message = "ping"
	if err := conn.SetDeadline(time.Now().Add(reachTimeout)); err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(conn, message); err != nil {
		t.Fatalf("enviar: %v", err)
	}
	reply := make([]byte, len(message))
	if _, err := io.ReadFull(conn, reply); err != nil || string(reply) != message {
		t.Fatalf("eco = %q, %v", reply, err)
	}
}

func TestSitesCanRepeatManagementNetwork(t *testing.T) {
	repeated := netip.MustParsePrefix("10.254.200.0/24")
	lab := New(t, Options{Sites: 2, ManagementNetworks: []netip.Prefix{repeated, repeated}})
	for i, site := range lab.Sites {
		target := netip.AddrPortFrom(site.Equipment.Addr, EquipmentPort)
		if site.ManagementNetwork != repeated || !site.Router.ReachesTCP(target, reachTimeout) {
			t.Errorf("site %d não alcança o equipamento em %v", i+1, site.ManagementNetwork)
		}
	}
}

func TestDoRunsInsideNamespaceAndReturns(t *testing.T) {
	lab := New(t, Options{})
	interfaces := func() []string {
		t.Helper()
		all, err := net.Interfaces()
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, i := range all {
			names = append(names, i.Name)
		}
		slices.Sort(names)
		return names
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	outside := interfaces()

	var inside []string
	if err := lab.Hub.Do(func() error { inside = interfaces(); return nil }); err != nil {
		t.Fatal(err)
	}
	if want := []string{wanInterface, "lo"}; !slices.Equal(inside, want) {
		t.Errorf("interfaces no hub = %v, esperado %v", inside, want)
	}

	sentinel := errors.New("falha esperada")
	if err := lab.Hub.Do(func() error { return sentinel }); !errors.Is(err, sentinel) {
		t.Errorf("erro de fn não foi devolvido: %v", err)
	}
	if err := lab.Hub.Do(func() error { panic("de propósito") }); err == nil {
		t.Error("pânico em fn deveria virar erro")
	}
	if err := lab.Hub.Do(func() error { runtime.Goexit(); return nil }); err == nil {
		t.Error("fn que encerra a goroutine deveria virar erro")
	}
	if after := interfaces(); !slices.Equal(after, outside) {
		t.Errorf("o processo ficou em outro namespace: %v, antes %v", after, outside)
	}
}

// Critério da tarefa: duas redes em sequência, sem resíduo nem conflito.
func TestConsecutiveLabsLeaveNothingBehind(t *testing.T) {
	for i := range 2 {
		t.Run(fmt.Sprintf("rede %d", i+1), func(t *testing.T) {
			lab := New(t, Options{Sites: 1, Devices: 1})
			lab.Hub.AddWireGuard(WireGuardConfig{Address: hubTunnelAddr, ListenPort: hubPort})
			if !lab.Devices[0].ReachesICMP(lab.Hub.Addr, reachTimeout) {
				t.Error("o dispositivo não alcança o hub pela internet simulada")
			}
		})
		assertNoLeftovers(t)
	}
}

// assertNoLeftovers confere que não há namespace da rede simulada. Segura a
// trava para não confundir a rede de outro processo com sobra.
func assertNoLeftovers(t *testing.T) {
	t.Helper()
	lock, err := acquireLock(t.Context(), t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = lock.Close() }()
	names, err := listNamespaces(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(names) > 0 {
		t.Errorf("namespaces que sobraram: %v", names)
	}
}

// Critério da tarefa: nada muda no namespace inicial da máquina, nem durante o
// uso nem depois.
func TestHostNetworkIsUntouched(t *testing.T) {
	before := hostNetwork(t)
	t.Run("rede", func(t *testing.T) {
		lab := New(t, Options{Sites: 1, Devices: 1})
		hubWG := lab.Hub.AddWireGuard(WireGuardConfig{Address: hubTunnelAddr, ListenPort: hubPort})
		addr := netip.MustParseAddr("10.255.10.1")
		tunnelToHub(hubWG, lab.Devices[0], addr, []netip.Prefix{hostPrefix(addr)}, []netip.Prefix{hubTunnelAddr.Masked()})
		if _, err := lab.Hub.Run("nft", "add", "table", "inet", "cxt_test"); err != nil {
			t.Fatal(err)
		}
		if !lab.Devices[0].ReachesICMP(hubTunnelAddr.Addr(), reachTimeout) {
			t.Error("o túnel não funciona")
		}
		compareHostNetwork(t, "durante", before)
	})
	compareHostNetwork(t, "depois", before)
}

func compareHostNetwork(t *testing.T, moment string, before map[string]string) {
	t.Helper()
	after := hostNetwork(t)
	for what, want := range before {
		// O conteúdo não vai para a saída: é a rede real da máquina, e a do
		// CI é pública.
		if after[what] != want {
			t.Errorf("%s: %q mudou no namespace inicial (confira também se outro "+
				"programa, como o Docker, mexeu na rede agora)", moment, what)
		}
	}
	if strings.Contains(after["ip -br link"], Prefix) {
		t.Errorf("%s: há interface %s* no namespace inicial", moment, Prefix)
	}
}

// expires é o prazo de rotas IPv6 aprendidas, que muda sozinho.
var expires = regexp.MustCompile(` expires \d+sec`)

func hostNetwork(t *testing.T) map[string]string {
	t.Helper()
	requirePrivilege(t)
	state := map[string]string{}
	for _, command := range []string{
		"ip -br link",
		"ip -br addr",
		"ip -4 route show table all",
		"ip -6 route show table all",
		"ip -4 rule",
		"ip -6 rule",
		"nft -s list ruleset",
	} {
		fields := strings.Fields(command)
		out, err := run(t.Context(), nil, fields[0], fields[1:]...)
		if err != nil {
			t.Fatal(err)
		}
		state[command] = expires.ReplaceAllString(out, "")
	}
	for _, path := range []string{
		"/proc/sys/net/ipv4/ip_forward",
		"/proc/sys/net/ipv4/conf/all/rp_filter",
		"/proc/sys/net/ipv4/conf/default/rp_filter",
	} {
		content, err := os.ReadFile(path) //nolint:gosec // caminhos fixos acima
		if err != nil {
			t.Fatal(err)
		}
		state[path] = string(content)
	}
	return state
}
