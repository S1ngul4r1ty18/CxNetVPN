//go:build linux && netns

package netns

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"testing"
	"time"
)

const (
	// setupTimeout limita cada comando de montagem.
	setupTimeout = 15 * time.Second
	// cleanupTimeout limita a limpeza inteira, que não depende do prazo do
	// teste: ela roda justamente quando ele já venceu.
	cleanupTimeout = 30 * time.Second
	// maxDeadlineMargin é quanto antes do prazo do "go test" a rede é
	// desmontada. Quando o prazo vence, o processo morre sem limpar nada.
	maxDeadlineMargin = 10 * time.Second
)

// Options descreve a rede a montar. O hub e a "internet" existem sempre.
type Options struct {
	// Sites é a quantidade de sites, cada um com seu equipamento.
	Sites int
	// Devices é a quantidade de dispositivos.
	Devices int
	// ManagementNetworks troca a rede de gerência dos primeiros sites, na
	// ordem. Pode repetir, para testar redes iguais em sites diferentes.
	// Site sem valor aqui recebe 10.254.N.0/24.
	ManagementNetworks []netip.Prefix
}

// Lab é uma rede simulada montada. É desmontada sozinha ao fim do teste.
type Lab struct {
	// Internet liga todos os outros e encaminha entre eles. Só conhece os
	// blocos de documentação: não tem rota para redes de gerência nem da VPN.
	Internet *Node
	Hub      *Node
	Sites    []*Site
	Devices  []*Node

	tb     testing.TB
	ctx    context.Context //nolint:containedctx // prazo da rede inteira, ligado ao do teste
	cancel context.CancelFunc

	// setupMu impede que um namespace nasça durante a limpeza.
	setupMu sync.Mutex
	closed  bool

	closersMu sync.Mutex
	closers   []io.Closer
}

// Site é um site simulado: o roteador, no papel do Mikrotik, e um equipamento
// na rede de gerência atrás dele.
type Site struct {
	Router    *Node
	Equipment *Node
	// ManagementNetwork é a rede de gerência entre os dois.
	ManagementNetwork netip.Prefix
	// ManagementAddr é o endereço do roteador nessa rede.
	ManagementAddr netip.Addr
}

// New monta a rede e agenda a desmontagem para o fim do teste.
//
// Sem root, o teste se declara pulado. Com root, a falta de qualquer outra
// coisa é falha, para um ambiente incompleto não passar por verde.
//
// Só existe uma rede simulada por vez na máquina: New espera a de outro teste
// ou processo terminar. Por isso um teste não pode montar duas.
func New(tb testing.TB, opts Options) *Lab {
	tb.Helper()
	requirePrivilege(tb)
	requireTools(tb)

	plan, err := newAddressPlan(opts)
	if err != nil {
		tb.Fatalf("rede simulada: %v", err)
	}

	l := &Lab{tb: tb}
	l.ctx, l.cancel = labContext(tb)

	lock, err := acquireLock(l.ctx, tb.Logf)
	if err != nil {
		l.cancel()
		tb.Fatalf("rede simulada: %v", err)
	}
	l.watch(lock)

	removed, err := sweep(l.ctx)
	if err != nil {
		tb.Fatalf("rede simulada: limpar sobras de execução anterior: %v", err)
	}
	if len(removed) > 0 {
		tb.Logf("rede simulada: removidas sobras de execução anterior: %v", removed)
	}

	l.build(plan)
	return l
}

// labContext devolve um contexto que vence um pouco antes do prazo do teste.
func labContext(tb testing.TB) (context.Context, context.CancelFunc) {
	if t, ok := tb.(interface{ Deadline() (time.Time, bool) }); ok {
		if deadline, ok := t.Deadline(); ok {
			margin := min(maxDeadlineMargin, time.Until(deadline)/5)
			return context.WithDeadline(context.Background(), deadline.Add(-margin))
		}
	}
	return context.WithCancel(context.Background())
}

// watch garante a desmontagem nos três fins possíveis: o teste terminou (bem,
// mal ou em pânico), o prazo está para vencer ou chegou um sinal. SIGKILL não
// se captura: as sobras dele saem na execução seguinte.
func (l *Lab) watch(lock io.Closer) {
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	finished := make(chan struct{})

	l.tb.Cleanup(func() {
		expired := errors.Is(l.ctx.Err(), context.DeadlineExceeded)
		l.cancel()
		err := l.teardown()
		signal.Stop(signals)
		close(finished)
		if closeErr := lock.Close(); closeErr != nil {
			err = errors.Join(err, closeErr)
		}
		if err != nil {
			l.tb.Errorf("rede simulada: desmontar: %v", err)
		}
		if expired {
			l.tb.Errorf("rede simulada: desmontada antes do fim do teste, porque o prazo do go test ia vencer")
		}
	})

	go func() {
		select {
		case <-finished:
		case <-l.ctx.Done():
			// O erro, se houver, reaparece na desmontagem do fim do teste.
			_ = l.teardown()
		case sig := <-signals:
			l.cancel()
			if err := l.teardown(); err != nil {
				fmt.Fprintf(os.Stderr, "rede simulada: desmontar após %v: %v\n", sig, err)
			}
			// Devolve ao sinal o efeito normal, para quem chamou ver que o
			// processo foi interrompido.
			signal.Reset(sig)
			if s, ok := sig.(syscall.Signal); ok {
				_ = syscall.Kill(os.Getpid(), s)
			}
		}
	}()
}

// teardown fecha o que está aberto e remove todos os namespaces. Pode ser
// chamada mais de uma vez; se falhar, a chamada seguinte tenta de novo.
func (l *Lab) teardown() error {
	l.setupMu.Lock()
	defer l.setupMu.Unlock()
	if l.closed {
		return nil
	}

	l.closersMu.Lock()
	for _, c := range l.closers {
		_ = c.Close()
	}
	l.closers = nil
	l.closersMu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
	defer cancel()
	if _, err := sweep(ctx); err != nil {
		return err
	}
	l.closed = true
	return nil
}

// closeAtEnd agenda o fechamento de c para a desmontagem.
func (l *Lab) closeAtEnd(c io.Closer) {
	l.closersMu.Lock()
	defer l.closersMu.Unlock()
	if l.ctx.Err() != nil {
		_ = c.Close()
		return
	}
	l.closers = append(l.closers, c)
}

// build cria os namespaces e as ligações do plano.
func (l *Lab) build(plan addressPlan) {
	l.tb.Helper()

	l.Internet = l.addNode("internet", true)
	l.Hub = l.addNode("hub", true)
	l.connectToInternet(l.Hub, plan.hub)

	for i, s := range plan.sites {
		site := &Site{
			Router:            l.addNode(fmt.Sprintf("site%d", i+1), true),
			Equipment:         l.addNode(fmt.Sprintf("equip%d", i+1), false),
			ManagementNetwork: s.management,
			ManagementAddr:    s.gateway,
		}
		l.connectToInternet(site.Router, s.wan)

		l.link(site.Router, lanInterface, site.Equipment, lanInterface)
		site.Router.AddAddress(lanInterface, netip.PrefixFrom(s.gateway, s.management.Bits()))
		site.Equipment.AddAddress(lanInterface, netip.PrefixFrom(s.equipment, s.management.Bits()))
		site.Equipment.addDefaultRoute(s.gateway)
		site.Equipment.Addr = s.equipment
		site.Equipment.ListenTCP(EquipmentPort)

		l.Sites = append(l.Sites, site)
	}

	for i, wan := range plan.devices {
		device := l.addNode(fmt.Sprintf("device%d", i+1), false)
		l.connectToInternet(device, wan)
		l.Devices = append(l.Devices, device)
	}
}

// addNode cria um namespace. O encaminhamento e o rp_filter são sempre
// definidos, porque o valor inicial é herdado da máquina.
func (l *Lab) addNode(role string, forward bool) *Node {
	l.tb.Helper()

	n := &Node{Namespace: Prefix + role, role: role, lab: l}
	if err := l.createNamespace(n.Namespace); err != nil {
		l.tb.Fatalf("rede simulada: criar %s: %v", n.Namespace, err)
	}
	forwarding := "net.ipv4.ip_forward=0"
	if forward {
		forwarding = "net.ipv4.ip_forward=1"
	}
	n.mustRun("sysctl", "-q", "-w", forwarding,
		"net.ipv4.conf.all.rp_filter=0", "net.ipv4.conf.default.rp_filter=0")
	n.mustIP("link", "set", "lo", "up")
	return n
}

func (l *Lab) createNamespace(name string) error {
	l.setupMu.Lock()
	defer l.setupMu.Unlock()
	if err := l.ctx.Err(); err != nil {
		return err
	}
	_, err := run(l.ctx, nil, "ip", "netns", "add", name)
	return err
}

// link cria um par de interfaces virtuais já dentro dos dois namespaces: nada
// passa pelo namespace inicial da máquina.
func (l *Lab) link(a *Node, ifaceA string, b *Node, ifaceB string) {
	l.tb.Helper()
	a.mustIP("link", "add", "name", ifaceA, "type", "veth",
		"peer", "name", ifaceB, "netns", b.Namespace)
	a.mustIP("link", "set", ifaceA, "up")
	b.mustIP("link", "set", ifaceB, "up")
}

func (l *Lab) connectToInternet(n *Node, w wanLink) {
	l.tb.Helper()
	port := Prefix + n.role
	l.link(n, wanInterface, l.Internet, port)
	n.AddAddress(wanInterface, netip.PrefixFrom(w.node, w.prefix.Bits()))
	l.Internet.AddAddress(port, netip.PrefixFrom(w.gateway, w.prefix.Bits()))
	n.addDefaultRoute(w.gateway)
	n.Addr = w.node
}
