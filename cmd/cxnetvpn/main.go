// Comando cxnetvpn: serviço do hub e ferramentas de administração (spec 009).
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/S1ngul4r1ty18/CxNetVPN/internal/config"
)

// Preenchidas no build com -ldflags "-X main.version=... -X main.commit=...
// -X main.date=...". Os nomes são usados pelo Makefile e pelo CI.
var (
	version = "dev"
	commit  = "desconhecido"
	date    = "desconhecida"
)

// Códigos de saída.
const (
	exitOK             = 0
	exitError          = 1
	exitNotImplemented = 2
)

type command struct {
	name    string
	summary string
	// run nulo quer dizer que o comando ainda não foi implementado.
	run func(ctx context.Context, configPath string, stdout, stderr io.Writer) int
}

var commands = []command{
	{"serve", "inicia o serviço", serve},
	{"init", "prepara o hub e cria o primeiro Admin", nil},
	{"admin", "cria um Admin ou redefine o acesso (create, reset)", nil},
	{"allowlist", "lista e altera os IPs autorizados (list, add, remove)", nil},
	{"status", "mostra o resumo do hub", nil},
	{"apply", "força um ciclo de reconciliação", nil},
	{"backup", "gera ou restaura um backup (create, restore)", nil},
	{"ca", "exporta o certificado da autoridade interna (export)", nil},
	{"migrate", "aplica ou lista as migrations", nil},
	{"version", "mostra versão, commit e data de build", printVersion},
}

func main() {
	os.Exit(run(context.Background(), os.Args[1:], os.Stdout, os.Stderr))
}

// run executa a linha de comando e devolve o código de saída. As mensagens não
// repetem os argumentos recebidos, que podem conter algo digitado por engano.
func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		printUsage(stderr)
		return exitError
	}
	switch args[0] {
	case "help", "-h", "-help", "--help":
		printUsage(stdout)
		return exitOK
	}

	for _, cmd := range commands {
		if cmd.name != args[0] {
			continue
		}
		if cmd.run == nil {
			printf(stderr, "cxnetvpn %s: ainda não implementado\n", cmd.name)
			return exitNotImplemented
		}
		configPath, err := parseFlags(cmd.name, args[1:])
		if errors.Is(err, flag.ErrHelp) {
			printf(stdout, "Uso: cxnetvpn %s [--config <caminho>]\n\n%s.\n", cmd.name, cmd.summary)
			return exitOK
		}
		if err != nil {
			printf(stderr, "cxnetvpn %s: %v\n", cmd.name, err)
			return exitError
		}
		return cmd.run(ctx, configPath, stdout, stderr)
	}

	printf(stderr, "cxnetvpn: comando desconhecido\n\n")
	printUsage(stderr)
	return exitError
}

// parseFlags lê as opções comuns a todos os comandos (spec 009, RF-13).
func parseFlags(name string, args []string) (configPath string, err error) {
	flags := flag.NewFlagSet(name, flag.ContinueOnError)
	flags.SetOutput(io.Discard) // as mensagens do pacote flag são em inglês
	flags.StringVar(&configPath, "config", config.DefaultPath, "")

	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return "", err
		}
		return "", errors.New("opção desconhecida ou sem valor; a opção aceita é --config <caminho>")
	}
	if flags.NArg() > 0 {
		return "", errors.New("argumento a mais; a opção aceita é --config <caminho>")
	}
	return configPath, nil
}

func printVersion(_ context.Context, _ string, stdout, _ io.Writer) int {
	printf(stdout, "cxnetvpn %s\ncommit: %s\ndata de build: %s\n", version, commit, date)
	return exitOK
}

func printUsage(w io.Writer) {
	var b strings.Builder
	b.WriteString("Uso: cxnetvpn <comando> [--config <caminho>]\n\nComandos:\n")
	for _, cmd := range commands {
		fmt.Fprintf(&b, "  %-10s %s", cmd.name, cmd.summary)
		if cmd.run == nil {
			b.WriteString(" [ainda não implementado]")
		}
		b.WriteByte('\n')
	}
	fmt.Fprintf(&b, "\nConfiguração padrão: %s\n", config.DefaultPath)
	printf(w, "%s", b.String())
}

// printf escreve no terminal. Falha de escrita ali não tem a quem ser avisada.
func printf(w io.Writer, format string, args ...any) {
	_, _ = fmt.Fprintf(w, format, args...)
}
