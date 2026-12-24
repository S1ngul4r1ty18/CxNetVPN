//go:build linux && netns

package netns

import (
	"bufio"
	"errors"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
)

// Os testes deste arquivo executam o próprio binário de teste em outro
// processo, que monta uma rede e termina mal.

const (
	helperEnv   = "CXT_NETNS_HELPER"
	helperReady = "rede do processo auxiliar pronta"

	helperFail    = "falha"
	helperPanic   = "panico"
	helperTimeout = "prazo"
	helperHang    = "espera"
)

// TestHelperProcess não é um teste: é o que roda no processo auxiliar.
func TestHelperProcess(t *testing.T) {
	mode := os.Getenv(helperEnv)
	if mode == "" {
		return
	}
	lab := New(t, Options{Sites: 1, Devices: 1})
	// Um processo que ninguém encerra, preso ao namespace.
	go func() { _, _ = lab.Hub.runContext(t.Context(), nil, "sleep", "300") }()

	_, _ = io.WriteString(os.Stdout, "\n"+helperReady+"\n")
	switch mode {
	case helperFail:
		t.Fatal("falha de propósito")
	case helperPanic:
		panic("pânico de propósito")
	default:
		select {}
	}
}

// startHelper inicia o processo auxiliar e espera a rede dele ficar pronta.
// A função devolvida espera o fim e devolve a saída e o estado de término.
func startHelper(t *testing.T, mode, timeout string) (process *os.Process, wait func() (string, *os.ProcessState)) {
	t.Helper()
	requirePrivilege(t)

	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), exe, //nolint:gosec // o próprio binário de teste
		"-test.run=^TestHelperProcess$", "-test.timeout="+timeout)
	cmd.Env = append(os.Environ(), helperEnv+"="+mode)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stderr = cmd.Stdout
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}

	var output strings.Builder
	lines := bufio.NewScanner(stdout)
	ready := false
	for !ready && lines.Scan() {
		output.WriteString(lines.Text() + "\n")
		ready = lines.Text() == helperReady
	}
	if !ready {
		_ = cmd.Wait()
		t.Fatalf("o processo auxiliar não montou a rede:\n%s", output.String())
	}

	return cmd.Process, func() (string, *os.ProcessState) {
		t.Helper()
		for lines.Scan() {
			output.WriteString(lines.Text() + "\n")
		}
		var exit *exec.ExitError
		if err := cmd.Wait(); err != nil && !errors.As(err, &exit) {
			t.Fatalf("esperar o processo auxiliar: %v", err)
		}
		return output.String(), cmd.ProcessState
	}
}

func assertNamespacesExist(t *testing.T) {
	t.Helper()
	names, err := listNamespaces(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(names, "cxt-site1") {
		t.Fatalf("o processo auxiliar deveria ter a rede montada; namespaces: %v", names)
	}
}

func TestCleanupWhenTestFails(t *testing.T) {
	for mode, message := range map[string]string{
		helperFail:  "falha de propósito",
		helperPanic: "pânico de propósito",
	} {
		t.Run(mode, func(t *testing.T) {
			_, wait := startHelper(t, mode, "2m")
			output, state := wait()
			if state.Success() || !strings.Contains(output, message) {
				t.Fatalf("o processo auxiliar deveria falhar com %q; saiu com %v:\n%s", message, state, output)
			}
			assertNoLeftovers(t)
		})
	}
}

// O prazo do go test mata o processo sem rodar limpeza nenhuma; a rede precisa
// ser desmontada antes, mesmo com o teste travado.
func TestCleanupBeforeTestTimeout(t *testing.T) {
	_, wait := startHelper(t, helperTimeout, "10s")
	output, state := wait()
	if state.Success() || !strings.Contains(output, "test timed out") {
		t.Fatalf("o processo auxiliar deveria estourar o prazo; saiu com %v:\n%s", state, output)
	}
	assertNoLeftovers(t)
}

func TestCleanupOnSignal(t *testing.T) {
	for _, sig := range []syscall.Signal{syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP} {
		t.Run(sig.String(), func(t *testing.T) {
			process, wait := startHelper(t, helperHang, "2m")
			assertNamespacesExist(t)
			if err := process.Signal(sig); err != nil {
				t.Fatal(err)
			}
			output, state := wait()
			if status, ok := state.Sys().(syscall.WaitStatus); !ok || !status.Signaled() || status.Signal() != sig {
				t.Errorf("o processo deveria terminar pelo sinal %v; saiu com %v:\n%s", sig, state, output)
			}
			assertNoLeftovers(t)
		})
	}
}

// SIGKILL não se captura: a rede sobra, e a execução seguinte a remove.
func TestNextRunSweepsAfterKill(t *testing.T) {
	process, wait := startHelper(t, helperHang, "2m")
	assertNamespacesExist(t)
	if err := process.Kill(); err != nil {
		t.Fatal(err)
	}
	wait()

	t.Run("execução seguinte", func(t *testing.T) {
		start := time.Now()
		New(t, Options{})
		names, err := listNamespaces(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if want := []string{"cxt-hub", "cxt-internet"}; !slices.Equal(names, want) {
			t.Errorf("namespaces = %v, esperado só os da rede nova %v", names, want)
		}
		t.Logf("sobras removidas e rede nova montada em %v", time.Since(start).Round(time.Millisecond))
	})
	assertNoLeftovers(t)
}
