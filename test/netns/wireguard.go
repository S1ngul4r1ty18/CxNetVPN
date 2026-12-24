//go:build linux && netns

package netns

import (
	"crypto/ecdh"
	"crypto/rand"
	"fmt"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/S1ngul4r1ty18/CxNetVPN/internal/core"
)

// WireGuardConfig descreve uma interface WireGuard do kernel.
type WireGuardConfig struct {
	// Interface é o nome; vazio vira "cxt-wg0". Precisa do prefixo "cxt-".
	Interface string
	// Address é o endereço de túnel com o prefixo da rede.
	Address netip.Prefix
	// ListenPort é a porta UDP; zero deixa o kernel escolher.
	ListenPort uint16
}

// WireGuard é uma interface WireGuard de um nó. A chave privada é gerada na
// criação e entregue só ao kernel.
type WireGuard struct {
	Interface string
	PublicKey core.PublicKey

	node *Node
}

// Peer é um par de uma interface WireGuard.
type Peer struct {
	PublicKey core.PublicKey
	// AllowedIPs substitui a lista atual do par.
	AllowedIPs []netip.Prefix
	// Endpoint vazio: o par é quem inicia.
	Endpoint netip.AddrPort
	// Keepalive zero: desligado.
	Keepalive time.Duration
}

// AddWireGuard cria uma interface WireGuard no nó, com chave nova.
func (n *Node) AddWireGuard(cfg WireGuardConfig) *WireGuard {
	n.lab.tb.Helper()

	if cfg.Interface == "" {
		cfg.Interface = Prefix + "wg0"
	}
	if err := checkInterfaceName(cfg.Interface); err != nil {
		n.lab.tb.Fatalf("rede simulada: %v", err)
	}
	private, public, err := generateKey()
	if err != nil {
		n.lab.tb.Fatalf("rede simulada: gerar chave: %v", err)
	}

	n.mustIP("link", "add", "name", cfg.Interface, "type", "wireguard")
	args := []string{"set", cfg.Interface, "private-key", "/dev/stdin"}
	if cfg.ListenPort != 0 {
		args = append(args, "listen-port", strconv.Itoa(int(cfg.ListenPort)))
	}
	if _, err := n.RunInput(strings.NewReader(private.Reveal()+"\n"), "wg", args...); err != nil {
		n.lab.tb.Fatalf("rede simulada: configurar %s: %v", cfg.Interface, err)
	}
	n.AddAddress(cfg.Interface, cfg.Address)
	n.mustIP("link", "set", cfg.Interface, "up")

	return &WireGuard{Interface: cfg.Interface, PublicKey: public, node: n}
}

// SetPeer acrescenta um par à interface ou altera o que tem a mesma chave. Não
// cria rotas: use Node.AddRoute.
func (w *WireGuard) SetPeer(p Peer) {
	w.node.lab.tb.Helper()

	allowed := make([]string, len(p.AllowedIPs))
	for i, prefix := range p.AllowedIPs {
		allowed[i] = prefix.String()
	}
	args := []string{
		"set", w.Interface, "peer", p.PublicKey.String(),
		"persistent-keepalive", strconv.Itoa(int(p.Keepalive / time.Second)),
		"allowed-ips", strings.Join(allowed, ","),
	}
	if p.Endpoint.IsValid() {
		args = append(args, "endpoint", p.Endpoint.String())
	}
	w.node.mustRun("wg", args...)
}

// LastHandshake devolve o instante do último handshake com o par, com precisão
// de segundos, ou o instante zero se nunca houve. Par inexistente encerra o
// teste.
func (w *WireGuard) LastHandshake(peer core.PublicKey) time.Time {
	w.node.lab.tb.Helper()
	out := w.node.mustRun("wg", "show", w.Interface, "latest-handshakes")
	at, err := parseHandshake(out, peer)
	if err != nil {
		w.node.lab.tb.Fatalf("rede simulada: %s: %v", w.node.Namespace, err)
	}
	return at
}

// parseHandshake lê a saída de "wg show IFACE latest-handshakes": uma linha por
// par, com a chave pública e o instante em segundos, zero se nunca houve.
func parseHandshake(out string, peer core.PublicKey) (time.Time, error) {
	for line := range strings.Lines(out) {
		key, value, ok := strings.Cut(strings.TrimSpace(line), "\t")
		if !ok || key != peer.String() {
			continue
		}
		seconds, err := strconv.ParseInt(value, 10, 64)
		if err != nil {
			return time.Time{}, fmt.Errorf("instante de handshake inválido: %w", err)
		}
		if seconds == 0 {
			return time.Time{}, nil
		}
		return time.Unix(seconds, 0), nil
	}
	return time.Time{}, fmt.Errorf("par %v não existe na interface", peer)
}

func generateKey() (core.PrivateKey, core.PublicKey, error) {
	key, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return core.PrivateKey{}, core.PublicKey{}, err
	}
	return core.NewPrivateKey([core.KeySize]byte(key.Bytes())),
		core.PublicKey(key.PublicKey().Bytes()), nil
}
