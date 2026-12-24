package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// runMainEnv faz o binário de teste se comportar como o cxnetvpn. Assim o
// encerramento por sinal é testado em um processo de verdade.
const runMainEnv = "CXNETVPN_TEST_RUN_MAIN"

func TestMain(m *testing.M) {
	if os.Getenv(runMainEnv) == "1" {
		main()
		return
	}
	os.Exit(m.Run())
}

func runCLI(t *testing.T, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code = run(t.Context(), args, &out, &errOut)
	return code, out.String(), errOut.String()
}

func writeConfig(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "teste.toml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestVersionDefaults(t *testing.T) {
	code, stdout, stderr := runCLI(t, "version")
	if code != 0 || stderr != "" {
		t.Fatalf("código %d, stderr %q", code, stderr)
	}
	if want := "cxnetvpn dev\ncommit: desconhecido\ndata de build: desconhecida\n"; stdout != want {
		t.Errorf("saída = %q, esperado %q", stdout, want)
	}
}

// Os nomes das variáveis de -ldflags são contrato com o Makefile e o CI: um
// nome errado não falha no build, só deixa a versão vazia.
func TestVersionInjectedByLdflags(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "cxnetvpn")
	build := exec.CommandContext(t.Context(), "go", "build", "-o", bin, //nolint:gosec // argumentos fixos do teste
		"-ldflags", "-X main.version=v9.8.7 -X main.commit=abc1234 -X main.date=2026-01-02T03:04:05Z", ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	out, err := exec.CommandContext(t.Context(), bin, "version").Output() //nolint:gosec // binário recém-compilado
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"v9.8.7", "abc1234", "2026-01-02T03:04:05Z"} {
		if !strings.Contains(string(out), want) {
			t.Errorf("a saída não contém %q: %s", want, out)
		}
	}
}

func TestNotImplementedCommands(t *testing.T) {
	for _, args := range [][]string{
		{"init"}, {"admin", "create", "--email", "x"}, {"admin", "reset"}, {"allowlist", "list"},
		{"status"}, {"apply", "--dry-run"}, {"backup", "create"}, {"ca", "export"}, {"migrate", "--status"},
	} {
		code, stdout, stderr := runCLI(t, args...)
		if code != 2 || stdout != "" || !strings.Contains(stderr, "ainda não implementado") {
			t.Errorf("%v: código %d, stdout %q, stderr %q", args, code, stdout, stderr)
		}
	}
}

func TestUsageErrors(t *testing.T) {
	const typed = "digitado-por-engano"
	for _, args := range [][]string{
		{}, {typed}, {"serve", "--" + typed}, {"serve", "--config"}, {"version", typed},
	} {
		code, stdout, stderr := runCLI(t, args...)
		if code != 1 || stdout != "" || stderr == "" {
			t.Errorf("%v: código %d, stdout %q, stderr %q", args, code, stdout, stderr)
		}
		if strings.Contains(stderr, typed) {
			t.Errorf("%v: a mensagem repete o argumento: %q", args, stderr)
		}
	}
}

func TestHelp(t *testing.T) {
	for _, args := range [][]string{{"help"}, {"--help"}, {"serve", "--help"}} {
		code, stdout, stderr := runCLI(t, args...)
		if code != 0 || stderr != "" || !strings.Contains(stdout, "Uso: cxnetvpn") {
			t.Errorf("%v: código %d, stdout %q, stderr %q", args, code, stdout, stderr)
		}
	}
}

func TestServeRejectsInvalidConfig(t *testing.T) {
	path := writeConfig(t, "[vpn]\nlisten_port = 0\n")
	code, stdout, stderr := runCLI(t, "serve", "--config", path)
	if code != 1 || stdout != "" || !strings.Contains(stderr, "vpn.listen_port") {
		t.Errorf("código %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

func TestServeStopsOnSignal(t *testing.T) {
	path := writeConfig(t, `
[vpn]
public_endpoint = "vpn.example.net"
[web]
display_name = "Provedor Exemplo"
[alerts]
telegram_chat_id = -1000000000001
`)
	for _, sig := range []syscall.Signal{syscall.SIGTERM, syscall.SIGINT} {
		t.Run(sig.String(), func(t *testing.T) {
			// O fim do contexto mata o processo: ele não sobrevive ao teste.
			ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
			defer cancel()

			cmd := exec.CommandContext(ctx, os.Args[0], "serve", "--config", path) //nolint:gosec // o próprio binário de teste
			cmd.Env = append(os.Environ(), runMainEnv+"=1")
			var stderr bytes.Buffer
			cmd.Stderr = &stderr
			stdout, err := cmd.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}

			// A primeira linha só sai depois de os sinais estarem registrados.
			var lines []string
			scanner := bufio.NewScanner(stdout)
			for scanner.Scan() {
				lines = append(lines, scanner.Text())
				if len(lines) == 1 {
					if err := cmd.Process.Signal(sig); err != nil {
						t.Errorf("enviar sinal: %v", err)
						cancel()
					}
				}
			}
			if err := cmd.Wait(); err != nil {
				t.Fatalf("o serviço não encerrou com código 0: %v\n%s", err, stderr.String())
			}

			if len(lines) != 2 {
				t.Fatalf("esperadas 2 linhas de log, vieram %d: %q", len(lines), lines)
			}
			for i, want := range []string{"serviço iniciado", "serviço encerrado"} {
				var entry map[string]any
				if err := json.Unmarshal([]byte(lines[i]), &entry); err != nil {
					t.Fatalf("linha %q não é JSON: %v", lines[i], err)
				}
				if entry["msg"] != want || entry["level"] != "INFO" || entry["component"] != "serve" || entry["time"] == nil {
					t.Errorf("linha %d inesperada: %v", i, entry)
				}
			}
			all := strings.Join(lines, "\n") + stderr.String()
			for _, value := range []string{"vpn.example.net", "Provedor Exemplo", "1000000000001"} {
				if strings.Contains(all, value) {
					t.Errorf("o log contém um valor da configuração: %q", value)
				}
			}
		})
	}
}
