// Package config lê e valida o config.toml do CxNetVPN.
//
// Segredos não fazem parte do arquivo: a seção [paths] só diz onde eles ficam
// (spec 010, RF-05). Os erros apontam o campo e a regra, sem repetir o valor
// recusado: quem cola um segredo no campo errado não o encontra depois no log.
package config

import (
	"errors"
	"fmt"
	"io/fs"
	"net/netip"
	"os"
	"path/filepath"
	"time"

	"github.com/BurntSushi/toml"
)

// DefaultPath é o caminho do arquivo em produção (spec 009, RF-13).
const DefaultPath = "/etc/cxnetvpn/config.toml"

// DefaultDisplayName é o nome neutro do sistema, usado quando display_name
// está ausente ou vazio (spec 007, RF-33).
const DefaultDisplayName = "CxNetVPN"

// TLSMode é a origem do certificado do painel (spec 007, RF-02).
type TLSMode string

const (
	// TLSModeACME usa domínio e Let's Encrypt.
	TLSModeACME TLSMode = "acme"
	// TLSModeOwn usa a autoridade certificadora interna.
	TLSModeOwn TLSMode = "proprio"
)

// Config é a configuração já validada.
type Config struct {
	VPN    VPN
	Web    Web
	Alerts Alerts
	Backup Backup
	Paths  Paths
}

// VPN é a seção [vpn] (spec 003).
type VPN struct {
	Interface  string
	ListenPort uint16
	MTU        int
	Supernet   netip.Prefix
	HubAddress netip.Addr
	// SitePool é uma lista porque o plano de endereços padrão (três /24
	// seguidos) não cabe em um único prefixo.
	SitePool   []netip.Prefix
	DevicePool netip.Prefix
	NATPool    netip.Prefix
	// PublicEndpoint é o nome ou IP público do hub, sem porta. A porta é
	// ListenPort.
	PublicEndpoint string
}

// Web é a seção [web] (spec 007).
type Web struct {
	TLSMode     TLSMode
	Domain      string
	Listen      string
	SessionIdle time.Duration
	SessionMax  time.Duration
	DisplayName string
}

// Alerts é a seção [alerts] (spec 008).
type Alerts struct {
	OfflineAfter time.Duration
	// TelegramChatID zero quer dizer Telegram não configurado.
	TelegramChatID int64
}

// Backup é a seção [backup] (spec 010).
type Backup struct {
	// AgeRecipient é a chave pública age que cifra o backup. Vazia, o serviço
	// inicia, mas não gera backup.
	AgeRecipient string
}

// Paths é a seção [paths]. Depois de Load, todos os caminhos são absolutos.
type Paths struct {
	Database  string
	BackupDir string
	HubKey    string
	AppKey    string
	CAKey     string
	Secrets   string
}

// defaults devolve os valores padrão das specs. Falta só o public_endpoint,
// que não tem padrão possível.
func defaults() Config {
	return Config{
		VPN: VPN{
			Interface:  "cxvpn0",
			ListenPort: 51820,
			MTU:        1420,
			Supernet:   netip.MustParsePrefix("10.255.0.0/16"),
			HubAddress: netip.MustParseAddr("10.255.0.1"),
			SitePool: []netip.Prefix{
				netip.MustParsePrefix("10.255.1.0/24"),
				netip.MustParsePrefix("10.255.2.0/24"),
				netip.MustParsePrefix("10.255.3.0/24"),
			},
			DevicePool: netip.MustParsePrefix("10.255.10.0/24"),
			NATPool:    netip.MustParsePrefix("10.254.0.0/16"),
		},
		Web: Web{
			TLSMode:     TLSModeOwn,
			Listen:      ":443",
			SessionIdle: maxSessionIdle,
			SessionMax:  maxSessionLife,
			DisplayName: DefaultDisplayName,
		},
		Alerts: Alerts{OfflineAfter: 5 * time.Minute},
		Paths: Paths{ //nolint:gosec // G101: são caminhos, não segredos
			Database:  "/var/lib/cxnetvpn/cxnetvpn.db",
			BackupDir: "/var/backups/cxnetvpn",
			HubKey:    "/etc/cxnetvpn/hub.key",
			AppKey:    "/etc/cxnetvpn/app.key",
			CAKey:     "/etc/cxnetvpn/ca.key",
			Secrets:   "/etc/cxnetvpn/secrets.toml",
		},
	}
}

// Load lê e valida o arquivo. Caminhos relativos em [paths] valem a partir da
// pasta do arquivo, e não da pasta de onde o programa foi chamado.
func Load(path string) (Config, error) {
	content, err := os.ReadFile(path) //nolint:gosec // G304: o caminho vem do administrador, por --config
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return Config{}, fmt.Errorf("configuração %s: arquivo não encontrado", path)
	case errors.Is(err, fs.ErrPermission):
		return Config{}, fmt.Errorf("configuração %s: sem permissão de leitura", path)
	case err != nil:
		return Config{}, fmt.Errorf("ler a configuração: %w", err)
	}

	absolute, err := filepath.Abs(path)
	if err != nil {
		return Config{}, fmt.Errorf("resolver o caminho da configuração: %w", err)
	}
	cfg, err := parse(content, filepath.Dir(absolute))
	if err != nil {
		return Config{}, fmt.Errorf("configuração %s inválida:\n%w", path, err)
	}
	return cfg, nil
}

func parse(content []byte, baseDir string) (Config, error) {
	var root map[string]any
	if err := toml.Unmarshal(content, &root); err != nil {
		return Config{}, syntaxError(err)
	}

	cfg := defaults()
	r := &reader{}

	vpn := r.section(root, "vpn")
	vpn.text("interface", &cfg.VPN.Interface)
	vpn.port("listen_port", &cfg.VPN.ListenPort)
	vpn.integer("mtu", &cfg.VPN.MTU)
	vpn.prefix("supernet", &cfg.VPN.Supernet)
	vpn.addr("hub_address", &cfg.VPN.HubAddress)
	vpn.prefixes("site_pool", &cfg.VPN.SitePool)
	vpn.prefix("device_pool", &cfg.VPN.DevicePool)
	vpn.prefix("nat_pool", &cfg.VPN.NATPool)
	vpn.text("public_endpoint", &cfg.VPN.PublicEndpoint)
	vpn.rejectUnknown()

	web := r.section(root, "web")
	web.text("tls_mode", (*string)(&cfg.Web.TLSMode))
	web.text("domain", &cfg.Web.Domain)
	web.text("listen", &cfg.Web.Listen)
	web.duration("session_idle", &cfg.Web.SessionIdle)
	web.duration("session_max", &cfg.Web.SessionMax)
	web.text("display_name", &cfg.Web.DisplayName)
	web.rejectUnknown()

	alerts := r.section(root, "alerts")
	alerts.duration("offline_after", &cfg.Alerts.OfflineAfter)
	alerts.int64("telegram_chat_id", &cfg.Alerts.TelegramChatID)
	alerts.rejectUnknown()

	backup := r.section(root, "backup")
	backup.text("age_recipient", &cfg.Backup.AgeRecipient)
	backup.rejectUnknown()

	paths := r.section(root, "paths")
	for _, f := range cfg.Paths.fields() {
		paths.text(f.key, f.value)
	}
	paths.rejectUnknown()

	r.rejectUnknownSections(root)

	// Com campo ilegível, a validação compararia valores padrão com os do
	// arquivo e acusaria conflitos que não existem.
	if err := errors.Join(r.errs...); err != nil {
		return Config{}, err
	}
	if err := cfg.normalizeAndValidate(baseDir); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// pathField liga o nome de um campo de [paths] ao seu valor.
type pathField struct {
	key   string
	value *string
}

func (p *Paths) fields() []pathField {
	return []pathField{
		{"database", &p.Database},
		{"backup_dir", &p.BackupDir},
		{"hub_key", &p.HubKey},
		{"app_key", &p.AppKey},
		{"ca_key", &p.CAKey},
		{"secrets", &p.Secrets},
	}
}

// syntaxError traduz o erro da biblioteca de TOML. A mensagem original é
// descartada porque pode conter trechos do arquivo.
func syntaxError(err error) error {
	var parseErr toml.ParseError
	if !errors.As(err, &parseErr) {
		return errors.New("o arquivo não é um TOML válido")
	}
	if parseErr.LastKey == "" {
		return fmt.Errorf("linha %d: erro de sintaxe TOML", parseErr.Position.Line)
	}
	return fmt.Errorf("linha %d: erro de sintaxe TOML (último campo lido: %s)", parseErr.Position.Line, parseErr.LastKey)
}
