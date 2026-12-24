//go:build linux && netns

package netns

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"syscall"
	"time"
)

const (
	// EquipmentPort é a porta TCP em que o equipamento de cada site responde,
	// além de responder a ICMP.
	EquipmentPort uint16 = 8080

	wanInterface = Prefix + "wan"
	lanInterface = Prefix + "lan"

	// attemptTimeout limita cada tentativa de alcance; o tempo limite total é
	// de quem chama.
	attemptTimeout = time.Second
	retryInterval  = 50 * time.Millisecond
)

// Node é um namespace da rede simulada.
//
// Os métodos que montam algo encerram o teste se falharem; por isso, como
// testing.TB.Fatal, só podem ser chamados pela goroutine do teste.
type Node struct {
	// Namespace é o nome, com o prefixo, para usar com "ip netns".
	Namespace string
	// Addr é o endereço do nó na "internet" ou, no equipamento, na rede de
	// gerência.
	Addr netip.Addr

	role string
	lab  *Lab
}

// Run executa um comando dentro do namespace, sem shell, e devolve a saída
// padrão. O erro traz os argumentos e a saída de erro do comando.
func (n *Node) Run(name string, args ...string) (string, error) {
	return n.RunInput(nil, name, args...)
}

// RunInput é o Run com uma entrada padrão. É por ela que passa o que não pode
// aparecer nos argumentos, como uma chave privada, e o que é longo, como um
// conjunto de regras do nftables.
func (n *Node) RunInput(stdin io.Reader, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(n.lab.ctx, setupTimeout)
	defer cancel()
	return n.runContext(ctx, stdin, name, args...)
}

func (n *Node) runContext(ctx context.Context, stdin io.Reader, name string, args ...string) (string, error) {
	return run(ctx, stdin, "ip", append([]string{"netns", "exec", n.Namespace, name}, args...)...)
}

func (n *Node) mustRun(name string, args ...string) string {
	n.lab.tb.Helper()
	out, err := n.Run(name, args...)
	if err != nil {
		n.lab.tb.Fatalf("rede simulada: %s: %v", n.Namespace, err)
	}
	return out
}

func (n *Node) mustIP(args ...string) string {
	n.lab.tb.Helper()
	ctx, cancel := context.WithTimeout(n.lab.ctx, setupTimeout)
	defer cancel()
	out, err := run(ctx, nil, "ip", append([]string{"-n", n.Namespace}, args...)...)
	if err != nil {
		n.lab.tb.Fatalf("rede simulada: %s: %v", n.Namespace, err)
	}
	return out
}

// Do executa fn dentro do namespace, neste mesmo processo. Serve ao código que
// fala com o kernel por biblioteca (netlink, wgctrl) ou que abre soquetes: um
// soquete continua no namespace em que foi criado depois que fn termina.
//
// O namespace vale para a thread de fn, não para goroutines que ela iniciar.
// fn não pode chamar Fatal nem Skip do teste: deve devolver erro.
func (n *Node) Do(fn func() error) error {
	if err := n.lab.ctx.Err(); err != nil {
		return fmt.Errorf("%s: rede simulada encerrada: %w", n.Namespace, err)
	}
	result := make(chan error, 1)
	go func() {
		err := errors.New("a função encerrou a goroutine em vez de devolver erro")
		defer func() {
			if r := recover(); r != nil {
				err = fmt.Errorf("pânico: %v\n%s", r, debug.Stack())
			}
			result <- err
		}()
		err = inNamespace(n.Namespace, fn)
	}()
	if err := <-result; err != nil {
		return fmt.Errorf("%s: %w", n.Namespace, err)
	}
	return nil
}

// inNamespace leva a thread atual para o namespace, executa fn e a traz de
// volta. Se a volta falhar, a goroutine termina presa à thread e o Go a
// descarta, em vez de reutilizá-la no namespace errado.
func inNamespace(name string, fn func() error) error {
	runtime.LockOSThread()
	origin, err := os.Open("/proc/thread-self/ns/net")
	if err != nil {
		runtime.UnlockOSThread()
		return err
	}
	defer func() { _ = origin.Close() }()

	target, err := os.Open(filepath.Join("/run/netns", name)) //nolint:gosec // nome definido por addNode
	if err != nil {
		runtime.UnlockOSThread()
		return err
	}
	defer func() { _ = target.Close() }()

	if err := setns(target); err != nil {
		runtime.UnlockOSThread()
		return err
	}
	defer func() {
		if setns(origin) == nil {
			runtime.UnlockOSThread()
		}
	}()
	return fn()
}

func setns(f *os.File) error {
	// O pacote syscall não tem esta chamada, e golang.org/x/sys não está na
	// tabela de stack da spec 001.
	var number uintptr
	switch runtime.GOARCH {
	case "amd64":
		number = 308
	case "arm64":
		number = 268
	default:
		return fmt.Errorf("setns: arquitetura %s não prevista", runtime.GOARCH)
	}
	if _, _, errno := syscall.Syscall(number, f.Fd(), syscall.CLONE_NEWNET, 0); errno != 0 {
		return fmt.Errorf("setns: %w", errno)
	}
	return nil
}

// AddAddress acrescenta um endereço a uma interface do nó.
func (n *Node) AddAddress(iface string, addr netip.Prefix) {
	n.lab.tb.Helper()
	if err := checkAllowed(addr); err != nil {
		n.lab.tb.Fatalf("rede simulada: %s: %v", n.Namespace, err)
	}
	n.mustIP("addr", "add", addr.String(), "dev", iface)
}

// AddRoute acrescenta uma rota por uma interface do nó, ou troca a que houver.
func (n *Node) AddRoute(dst netip.Prefix, iface string) {
	n.lab.tb.Helper()
	n.mustIP("route", "replace", dst.String(), "dev", iface)
}

func (n *Node) addDefaultRoute(gateway netip.Addr) {
	n.lab.tb.Helper()
	n.mustIP("route", "add", "default", "via", gateway.String())
}

// ListenTCP abre uma porta em todos os endereços IPv4 do nó. Quem conecta
// recebe de volta o que enviar.
func (n *Node) ListenTCP(port uint16) {
	n.lab.tb.Helper()

	var listener net.Listener
	err := n.Do(func() error {
		var err error
		addr := netip.AddrPortFrom(netip.IPv4Unspecified(), port).String()
		listener, err = (&net.ListenConfig{}).Listen(n.lab.ctx, "tcp4", addr)
		return err
	})
	if err != nil {
		n.lab.tb.Fatalf("rede simulada: abrir a porta %d: %v", port, err)
	}
	n.lab.closeAtEnd(listener)

	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			n.lab.closeAtEnd(conn)
			go func() {
				_, _ = io.Copy(conn, conn)
				_ = conn.Close()
			}()
		}
	}()
}

// DialTCP abre uma conexão a partir do nó, em uma única tentativa. Serve para
// testar o que acontece com uma conexão já aberta. É fechada com a rede.
func (n *Node) DialTCP(dst netip.AddrPort, timeout time.Duration) (net.Conn, error) {
	var conn net.Conn
	err := n.Do(func() error {
		var err error
		conn, err = (&net.Dialer{Timeout: timeout}).DialContext(n.lab.ctx, "tcp4", dst.String())
		return err
	})
	if err != nil {
		return nil, err
	}
	n.lab.closeAtEnd(conn)
	return conn, nil
}

// ReachesTCP informa se o nó consegue conectar ao destino dentro do tempo
// limite. Volta assim que consegue; para concluir que não alcança, espera o
// tempo inteiro.
//
// Só a falta de alcance devolve false. Qualquer outro problema encerra o teste,
// para um teste de bloqueio não passar por engano.
func (n *Node) ReachesTCP(dst netip.AddrPort, timeout time.Duration) bool {
	n.lab.tb.Helper()
	return n.poll(timeout, func(ctx context.Context) (bool, error) {
		err := n.Do(func() error {
			conn, err := (&net.Dialer{}).DialContext(ctx, "tcp4", dst.String())
			if err != nil {
				return err
			}
			return conn.Close()
		})
		if err == nil {
			return true, nil
		}
		if isUnreachable(err) {
			return false, nil
		}
		return false, err
	})
}

// isUnreachable separa "a rede não deixou" de "o teste está errado".
func isUnreachable(err error) bool {
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return true
	}
	for _, errno := range []syscall.Errno{
		syscall.ECONNREFUSED, syscall.ECONNRESET, syscall.EHOSTUNREACH, syscall.ENETUNREACH,
		// Bloqueio no firewall local, par sem chave e par sem endereço.
		syscall.EPERM, syscall.EACCES, syscall.ENOKEY, syscall.EDESTADDRREQ,
	} {
		if errors.Is(err, errno) {
			return true
		}
	}
	return false
}

// ReachesICMP informa se o destino responde a ICMP eco do nó dentro do tempo
// limite, com as mesmas regras de ReachesTCP.
func (n *Node) ReachesICMP(dst netip.Addr, timeout time.Duration) bool {
	n.lab.tb.Helper()
	return n.reachesICMP(nil, dst, timeout)
}

// ReachesICMPFrom é o ReachesICMP com o endereço de origem escolhido, que
// precisa existir no nó.
func (n *Node) ReachesICMPFrom(src, dst netip.Addr, timeout time.Duration) bool {
	n.lab.tb.Helper()
	return n.reachesICMP([]string{"-I", src.String()}, dst, timeout)
}

func (n *Node) reachesICMP(options []string, dst netip.Addr, timeout time.Duration) bool {
	n.lab.tb.Helper()
	args := append([]string{"-n", "-q", "-c", "1", "-W", "1"}, options...)
	args = append(args, dst.String())

	return n.poll(timeout, func(ctx context.Context) (bool, error) {
		_, err := n.runContext(ctx, nil, "ping", args...)
		if err == nil {
			return true, nil
		}
		// O ping sai com 1 quando não há resposta e com 2 nos outros erros,
		// entre eles a falta de rota.
		var exit *exec.ExitError
		if ctx.Err() != nil || errors.As(err, &exit) &&
			(exit.ExitCode() == 1 || strings.Contains(err.Error(), "unreachable")) {
			return false, nil
		}
		return false, err
	})
}

// poll repete a tentativa até dar certo ou acabar o tempo.
func (n *Node) poll(timeout time.Duration, attempt func(context.Context) (bool, error)) bool {
	n.lab.tb.Helper()
	ctx, cancel := context.WithTimeout(n.lab.ctx, timeout)
	defer cancel()

	for {
		attemptCtx, cancelAttempt := context.WithTimeout(ctx, attemptTimeout)
		ok, err := attempt(attemptCtx)
		cancelAttempt()
		if n.lab.ctx.Err() != nil {
			n.lab.tb.Fatalf("rede simulada: %s: rede encerrada durante a verificação de alcance", n.Namespace)
		}
		if err != nil {
			n.lab.tb.Fatalf("rede simulada: verificar alcance: %v", err)
		}
		if ok {
			return true
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(retryInterval):
		}
	}
}
