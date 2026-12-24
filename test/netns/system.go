//go:build linux && netns

package netns

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// Prefix marca tudo o que é da rede simulada. A limpeza remove qualquer
// namespace que comece por ele, e nada além disso.
const Prefix = "cxt-"

// lockAddress é um soquete Unix abstrato, sem arquivo: o kernel o libera quando
// o processo morre, de qualquer jeito que seja.
const lockAddress = "@cxt-netns-lock"

const lockRetryInterval = 100 * time.Millisecond

// interfaceName: até 15 caracteres, limite do kernel.
var interfaceName = regexp.MustCompile(`^cxt-[a-z0-9-]{1,11}$`)

func checkInterfaceName(name string) error {
	if !interfaceName.MatchString(name) {
		return fmt.Errorf("nome de interface %q não segue %v", name, interfaceName)
	}
	return nil
}

// requirePrivilege pula o teste quando ele não roda como root.
func requirePrivilege(tb testing.TB) {
	tb.Helper()
	if os.Geteuid() == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), setupTimeout)
	defer cancel()
	if _, err := run(ctx, nil, "sudo", "-n", "true"); err != nil {
		tb.Skip("rede simulada exige root, e não há sudo sem senha (sudo -n) nesta máquina")
	}
	tb.Skip("rede simulada exige root; há sudo sem senha, então rode com: " +
		"go test -tags netns -exec 'sudo -n -E' ./test/netns/...")
}

func requireTools(tb testing.TB) {
	tb.Helper()
	for _, tool := range []string{"ip", "wg", "nft", "ping", "sysctl"} {
		if _, err := exec.LookPath(tool); err != nil {
			tb.Fatalf("rede simulada: falta o comando %s (veja docs/rede/rede-simulada.md): %v", tool, err)
		}
	}
}

// acquireLock espera a vez de usar a rede simulada. Sem isso, a limpeza de
// sobras de um processo derrubaria a rede de outro: "go test" roda pacotes em
// paralelo.
func acquireLock(ctx context.Context, logf func(string, ...any)) (io.Closer, error) {
	for waiting := false; ; waiting = true {
		lock, err := (&net.ListenConfig{}).Listen(ctx, "unix", lockAddress)
		if err == nil {
			return lock, nil
		}
		if !errors.Is(err, syscall.EADDRINUSE) {
			return nil, fmt.Errorf("obter a trava: %w", err)
		}
		if !waiting {
			logf("rede simulada: esperando outra rede simulada terminar")
		}
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("outra rede simulada está em uso (outro processo, ou duas no mesmo teste): %w", ctx.Err())
		case <-time.After(lockRetryInterval):
		}
	}
}

// sweep remove todos os namespaces com o prefixo, e com eles as interfaces,
// rotas e regras que têm dentro. Devolve os nomes removidos. Só pode ser
// chamada por quem tem a trava.
func sweep(ctx context.Context) ([]string, error) {
	names, err := listNamespaces(ctx)
	if err != nil {
		return nil, err
	}
	var removed []string
	var errs []error
	for _, name := range names {
		if err := removeNamespace(ctx, name); err != nil {
			errs = append(errs, err)
			continue
		}
		removed = append(removed, name)
	}
	return removed, errors.Join(errs...)
}

// removeNamespace encerra os processos que ficaram no namespace e o apaga. Com
// um processo vivo, o namespace continuaria existindo sem nome.
func removeNamespace(ctx context.Context, name string) error {
	// Erro aqui não impede a remoção: uma criação interrompida deixa um nome
	// sem namespace por trás.
	if out, err := run(ctx, nil, "ip", "netns", "pids", name); err == nil {
		for _, field := range strings.Fields(out) {
			pid, err := strconv.Atoi(field)
			if err != nil || pid <= 1 || pid == os.Getpid() {
				continue
			}
			_ = syscall.Kill(pid, syscall.SIGKILL)
		}
	}
	_, err := run(ctx, nil, "ip", "netns", "delete", name)
	return err
}

// listNamespaces devolve os namespaces da rede simulada que existem agora.
func listNamespaces(ctx context.Context) ([]string, error) {
	out, err := run(ctx, nil, "ip", "netns", "list")
	if err != nil {
		return nil, err
	}
	return parseNamespaces(out), nil
}

// parseNamespaces lê a saída de "ip netns list", em que o nome pode vir seguido
// de "(id: N)", e fica só com os que têm o prefixo.
func parseNamespaces(out string) []string {
	var names []string
	for line := range strings.Lines(out) {
		fields := strings.Fields(line)
		if len(fields) > 0 && strings.HasPrefix(fields[0], Prefix) {
			names = append(names, fields[0])
		}
	}
	slices.Sort(names)
	return names
}

// run executa um comando com argumentos separados, sem shell, e devolve a saída
// padrão. A entrada padrão nunca aparece no erro.
func run(ctx context.Context, stdin io.Reader, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...) //nolint:gosec // comandos fixos do próprio teste, sem shell
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	cmd.Stdin = stdin
	// Em grupo próprio, um Ctrl-C no terminal não atinge os comandos da
	// limpeza que ele mesmo provoca.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr

	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			err = errors.Join(err, ctx.Err())
		}
		return "", fmt.Errorf("%s %s: %w: %s", name, strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return stdout.String(), nil
}
