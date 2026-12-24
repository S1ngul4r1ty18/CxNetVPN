package main

import (
	"context"
	"io"
	"log/slog"
	"os/signal"
	"syscall"

	"github.com/S1ngul4r1ty18/CxNetVPN/internal/config"
)

// serve executa o serviço até receber SIGTERM ou SIGINT (spec 009, RF-01).
// Ainda sem painel e sem rede.
func serve(ctx context.Context, configPath string, stdout, stderr io.Writer) int {
	ctx, stop := signal.NotifyContext(ctx, syscall.SIGTERM, syscall.SIGINT)
	defer stop()

	if _, err := config.Load(configPath); err != nil {
		printf(stderr, "cxnetvpn serve: %v\n", err)
		return exitError
	}

	// O log vai para a saída padrão, coletada pelo journald (spec 008). Da
	// configuração, só o caminho do arquivo é registrado: os valores incluem
	// dados reais da rede.
	log := slog.New(slog.NewJSONHandler(stdout, nil)).With("component", "serve")
	log.Info("serviço iniciado", "version", version, "commit", commit, "config", configPath)

	<-ctx.Done()
	// Devolve os sinais ao comportamento padrão: se o encerramento travar, um
	// segundo sinal derruba o processo.
	stop()

	log.Info("serviço encerrado")
	return exitOK
}
