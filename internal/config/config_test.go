package config

import (
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// parseWith analisa a configuração mínima com as linhas dadas na seção
// indicada.
func parseWith(section, lines string) (Config, error) {
	content := "[" + section + "]\n" + lines + "\n"
	if section != "vpn" {
		content += "[vpn]\n"
	}
	if !strings.Contains(lines, "public_endpoint") {
		if section == "vpn" {
			content += `public_endpoint = "vpn.example.net"`
		} else {
			content += `public_endpoint = "vpn.example.net"` + "\n"
		}
	}
	return parse([]byte(content), "/base")
}

// requireFieldError confere que o erro existe e aponta o campo.
func requireFieldError(t *testing.T, err error, field string) {
	t.Helper()
	if err == nil {
		t.Fatalf("esperado erro no campo %s", field)
	}
	if !strings.Contains("\n"+err.Error(), "\n"+field+": ") {
		t.Fatalf("o erro não aponta o campo %s:\n%v", field, err)
	}
}

func TestLoadMinimalUsesDefaults(t *testing.T) {
	got, err := Load(filepath.Join("testdata", "minimal.toml"))
	if err != nil {
		t.Fatal(err)
	}
	want := defaults()
	want.VPN.PublicEndpoint = "vpn.example.net"
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Load =\n%+v\nesperado\n%+v", got, want)
	}
	if got.Web.DisplayName != "CxNetVPN" || got.Web.TLSMode != "proprio" || got.VPN.ListenPort != 51820 {
		t.Errorf("padrões das specs não aplicados: %+v", got)
	}
}

func TestLoadComplete(t *testing.T) {
	got, err := Load(filepath.Join("testdata", "complete.toml"))
	if err != nil {
		t.Fatal(err)
	}
	base, err := filepath.Abs("testdata")
	if err != nil {
		t.Fatal(err)
	}
	want := Config{
		VPN: VPN{
			Interface:      "hub-teste",
			ListenPort:     51999,
			MTU:            1380,
			Supernet:       netip.MustParsePrefix("10.20.0.0/16"),
			HubAddress:     netip.MustParseAddr("10.20.0.1"),
			SitePool:       []netip.Prefix{netip.MustParsePrefix("10.20.1.0/24"), netip.MustParsePrefix("10.20.2.0/23")},
			DevicePool:     netip.MustParsePrefix("10.20.10.0/24"),
			NATPool:        netip.MustParsePrefix("10.21.0.0/16"),
			PublicEndpoint: "192.0.2.10",
		},
		Web: Web{
			TLSMode:     TLSModeACME,
			Domain:      "vpn.example.net",
			Listen:      "198.51.100.7:8443",
			SessionIdle: 30 * time.Minute,
			SessionMax:  24 * time.Hour,
			DisplayName: "Provedor Exemplo - VPN de Gerência",
		},
		Alerts: Alerts{OfflineAfter: 10 * time.Minute, TelegramChatID: -1000000000001},
		Backup: Backup{AgeRecipient: "age1" + strings.Repeat("q", 58)},
		Paths: Paths{ //nolint:gosec // G101: são caminhos, não segredos
			Database:  filepath.Join(base, "tmp/hub.db"),
			BackupDir: filepath.Join(base, "tmp/backups"),
			HubKey:    "/srv/teste/hub.key",
			AppKey:    "/srv/teste/app.key",
			CAKey:     "/srv/teste/ca.key",
			Secrets:   "/srv/teste/secrets.toml",
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Load =\n%+v\nesperado\n%+v", got, want)
	}
}

func TestLoadFileErrors(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "ausente.toml")
	if _, err := Load(missing); err == nil || !strings.Contains(err.Error(), "não encontrado") {
		t.Errorf("arquivo ausente: erro = %v", err)
	}
	if _, err := Load(t.TempDir()); err == nil {
		t.Error("esperado erro ao ler uma pasta")
	}

	invalid := filepath.Join(t.TempDir(), "x.toml")
	if err := os.WriteFile(invalid, []byte("[web]\ntls_mode = \"x\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := Load(invalid)
	requireFieldError(t, err, "web.tls_mode")
	// Todos os problemas aparecem de uma vez.
	requireFieldError(t, err, "vpn.public_endpoint")
	if !strings.Contains(err.Error(), invalid) {
		t.Errorf("o erro não cita o arquivo: %v", err)
	}
}

func TestInvalidFields(t *testing.T) {
	tests := []struct {
		name, section, lines, field string
	}{
		{"campo desconhecido", "vpn", `listen_prt = 1`, "vpn.listen_prt"},
		{"nome com maiúscula", "vpn", `MTU = 1400`, "vpn.MTU"},
		{"seção desconhecida", "extra", `a = 1`, "extra"},
		{"segredo não é campo", "alerts", `telegram_token = "x"`, "alerts.telegram_token"},

		{"porta zero", "vpn", `listen_port = 0`, "vpn.listen_port"},
		{"porta alta", "vpn", `listen_port = 65536`, "vpn.listen_port"},
		{"porta negativa", "vpn", `listen_port = -1`, "vpn.listen_port"},
		{"porta como texto", "vpn", `listen_port = "51820"`, "vpn.listen_port"},
		{"mtu baixo", "vpn", `mtu = 1279`, "vpn.mtu"},
		{"mtu alto", "vpn", `mtu = 1501`, "vpn.mtu"},
		{"mtu fora de 32 bits", "vpn", `mtu = 4294968716`, "vpn.mtu"},
		{"interface com espaço", "vpn", `interface = "cx vpn"`, "vpn.interface"},
		{"interface longa", "vpn", `interface = "abcdefghijklmnop"`, "vpn.interface"},
		{"interface de tipo errado", "vpn", `interface = 1`, "vpn.interface"},

		{"bloco malformado", "vpn", `supernet = "10.255.0.0"`, "vpn.supernet"},
		{"bloco IPv6", "vpn", `nat_pool = "2001:db8::/32"`, "vpn.nat_pool"},
		{"bloco com bits de host", "vpn", `nat_pool = "10.254.0.1/16"`, "vpn.nat_pool"},
		{"bloco grande demais", "vpn", `nat_pool = "0.0.0.0/0"`, "vpn.nat_pool"},
		{"bloco pequeno demais", "vpn", `device_pool = "10.255.10.0/31"`, "vpn.device_pool"},
		{"bloco de tipo errado", "vpn", `device_pool = 10`, "vpn.device_pool"},
		{"site_pool como texto", "vpn", `site_pool = "10.255.1.0/24"`, "vpn.site_pool"},
		{"site_pool vazio", "vpn", `site_pool = []`, "vpn.site_pool"},
		{"site_pool com número", "vpn", `site_pool = [1]`, "vpn.site_pool"},
		{"site_pool com item malformado", "vpn", `site_pool = ["10.255.1.0/24", "x"]`, "vpn.site_pool"},

		{"sites sobrepostos entre si", "vpn", `site_pool = ["10.255.1.0/24", "10.255.0.128/25", "10.255.1.128/25"]`, "vpn.site_pool"},
		{"dispositivos sobre sites", "vpn", `device_pool = "10.255.2.0/25"`, "vpn.device_pool"},
		{"tradução sobre a super-rede", "vpn", `nat_pool = "10.255.128.0/17"`, "vpn.nat_pool"},
		{"tradução contém a super-rede", "vpn", `nat_pool = "10.0.0.0/8"`, "vpn.nat_pool"},
		{"sites fora da super-rede", "vpn", `site_pool = ["10.253.1.0/24"]`, "vpn.site_pool"},
		{"dispositivos maior que a super-rede", "vpn", `device_pool = "10.0.0.0/8"`, "vpn.device_pool"},
		{"hub fora da super-rede", "vpn", `hub_address = "10.253.0.1"`, "vpn.hub_address"},
		{"hub no bloco de sites", "vpn", `hub_address = "10.255.1.1"`, "vpn.hub_address"},
		{"hub no bloco de dispositivos", "vpn", `hub_address = "10.255.10.1"`, "vpn.hub_address"},
		{"hub no endereço de rede", "vpn", `hub_address = "10.255.0.0"`, "vpn.hub_address"},
		{"hub no broadcast", "vpn", `hub_address = "10.255.255.255"`, "vpn.hub_address"},
		{"hub malformado", "vpn", `hub_address = "10.255.0"`, "vpn.hub_address"},
		{"hub de tipo errado", "vpn", `hub_address = true`, "vpn.hub_address"},

		{"modo de certificado", "web", `tls_mode = "nenhum"`, "web.tls_mode"},
		{"acme sem domínio", "web", `tls_mode = "acme"`, "web.domain"},
		{"domínio com esquema", "web", `domain = "https://vpn.example.net"`, "web.domain"},
		{"domínio é IP", "web", `domain = "192.0.2.1"`, "web.domain"},
		{"listen sem porta", "web", `listen = "192.0.2.1"`, "web.listen"},
		{"listen com porta zero", "web", `listen = ":0"`, "web.listen"},
		{"listen com porta alta", "web", `listen = ":65536"`, "web.listen"},
		{"listen com nome de serviço", "web", `listen = ":https"`, "web.listen"},
		{"listen com nome de host", "web", `listen = "vpn.example.net:443"`, "web.listen"},
		{"duração numérica", "web", `session_idle = 12`, "web.session_idle"},
		{"duração malformada", "web", `session_idle = "12 horas"`, "web.session_idle"},
		{"inatividade zero", "web", `session_idle = "0s"`, "web.session_idle"},
		{"inatividade acima da spec", "web", `session_idle = "12h1s"`, "web.session_idle"},
		{"vida acima da spec", "web", `session_max = "169h"`, "web.session_max"},
		{"inatividade maior que a vida", "web", `session_max = "1h"`, "web.session_idle"},

		{"offline curto", "alerts", `offline_after = "59s"`, "alerts.offline_after"},
		{"offline longo", "alerts", `offline_after = "25h"`, "alerts.offline_after"},
		{"chat como texto", "alerts", `telegram_chat_id = "1"`, "alerts.telegram_chat_id"},
		{"chave do backup malformada", "backup", `age_recipient = "age1abc"`, "backup.age_recipient"},

		{"caminho vazio", "paths", `database = ""`, "paths.database"},
		{"caminho com controle", "paths", `hub_key = "/etc/a\nb"`, "paths.hub_key"},
		{"caminhos repetidos", "paths", `app_key = "/etc/cxnetvpn/x/../hub.key"`, "paths.app_key"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := parseWith(tt.section, tt.lines)
			requireFieldError(t, err, tt.field)
		})
	}
}

func TestSectionMustBeTable(t *testing.T) {
	_, err := parse([]byte("vpn = 1\n"), "/base")
	requireFieldError(t, err, "vpn")
}

func TestPublicEndpoint(t *testing.T) {
	label63 := strings.Repeat("a", 63)
	// Quatro rótulos: 63+1+63+1+63+1+61 = 253.
	name253 := strings.Join([]string{label63, label63, label63, strings.Repeat("b", 61)}, ".")

	valid := []string{
		"192.0.2.10", "2001:db8::1", "vpn.example.net", "VPN.Example.NET",
		"hub-1.example.net", "1a.example.net", "hub", label63 + ".example.net", name253,
	}
	for _, v := range valid {
		cfg, err := parseWith("vpn", fmt.Sprintf("public_endpoint = %q", v))
		if err != nil {
			t.Errorf("%q deveria ser aceito: %v", v, err)
		} else if cfg.VPN.PublicEndpoint != v {
			t.Errorf("%q virou %q", v, cfg.VPN.PublicEndpoint)
		}
	}

	invalid := map[string]string{
		"vazio":                  ``,
		"só espaço":              ` `,
		"espaço na ponta":        `vpn.example.net `,
		"espaço no meio":         `vpn example.net`,
		"aspas":                  `vpn\"example.net`,
		"ponto e vírgula":        `vpn.example.net;x`,
		"barra":                  `vpn.example.net/x`,
		"contrabarra":            `vpn\\example.net`,
		"cifrão":                 `$vpn.example.net`,
		"colchetes":              `[2001:db8::1]`,
		"sublinhado":             `vpn_1.example.net`,
		"com porta":              `vpn.example.net:51820`,
		"IP com porta":           `192.0.2.10:51820`,
		"quebra de linha":        `vpn.example.net\n`,
		"tabulação":              `vpn\texample.net`,
		"nulo":                   `vpn\u0000.example.net`,
		"letra não ASCII":        `gerência.example.net`,
		"hífen no início":        `-vpn.example.net`,
		"hífen no fim":           `vpn-.example.net`,
		"rótulo vazio":           `vpn..example.net`,
		"ponto final":            `vpn.example.net.`,
		"rótulo de 64":           label63 + `a.example.net`,
		"254 no total":           name253 + `b`,
		"IPv4 fora da faixa":     `192.0.2.256`,
		"IPv4 incompleto":        `192.0.2`,
		"não especificado":       `0.0.0.0`,
		"zona de IPv6":           `fe80::1%eth0`,
		"injeção na zona do IP":  `fe80::1%x; /system reset`,
		"injeção com nova linha": `192.0.2.10\nAllowedIPs = 0.0.0.0/0`,
	}
	for name, v := range invalid {
		t.Run(name, func(t *testing.T) {
			_, err := parseWith("vpn", `public_endpoint = "`+v+`"`)
			requireFieldError(t, err, "vpn.public_endpoint")
		})
	}
}

func TestDisplayName(t *testing.T) {
	valid := map[string]struct{ lines, want string }{
		"ausente":              {``, "CxNetVPN"},
		"vazio":                {`display_name = ""`, "CxNetVPN"},
		"só espaços":           {`display_name = "   "`, "CxNetVPN"},
		"espaços nas pontas":   {`display_name = "  Provedor Exemplo "`, "Provedor Exemplo"},
		"60 acentuados":        {`display_name = "` + strings.Repeat("ê", 60) + `"`, strings.Repeat("ê", 60)},
		"60 depois do corte":   {`display_name = " ` + strings.Repeat("ç", 60) + ` "`, strings.Repeat("ç", 60)},
		"marcação fica intata": {`display_name = "<b>Exemplo</b>"`, "<b>Exemplo</b>"},
	}
	for name, tt := range valid {
		t.Run(name, func(t *testing.T) {
			cfg, err := parseWith("web", tt.lines)
			if err != nil {
				t.Fatal(err)
			}
			if cfg.Web.DisplayName != tt.want {
				t.Errorf("display_name = %q, esperado %q", cfg.Web.DisplayName, tt.want)
			}
		})
	}

	invalid := map[string]string{
		"61 acentuados":              strings.Repeat("ê", 61),
		"quebra de linha":            `Provedor\nExemplo`,
		"quebra de linha na ponta":   `Provedor Exemplo\n`,
		"tabulação":                  `Provedor\tExemplo`,
		"separador de linha U+2028":  `Provedor\u2028Exemplo`,
		"inversão de direção U+202E": `Provedor\u202EExemplo`,
		"largura zero U+200B":        `Provedor\u200BExemplo`,
	}
	for name, v := range invalid {
		t.Run(name, func(t *testing.T) {
			_, err := parseWith("web", `display_name = "`+v+`"`)
			requireFieldError(t, err, "web.display_name")
		})
	}
}

func TestListenAcceptsIPAndPort(t *testing.T) {
	for _, v := range []string{":443", "127.0.0.1:8443", "[2001:db8::1]:443"} {
		if _, err := parseWith("web", fmt.Sprintf("listen = %q", v)); err != nil {
			t.Errorf("%q deveria ser aceito: %v", v, err)
		}
	}
}

// Quem cola um segredo no arquivo por engano não pode encontrá-lo na mensagem
// de erro, que vai para o journald.
func TestErrorsDoNotRepeatRejectedValue(t *testing.T) {
	const pasted = "VALOR-COLADO-POR-ENGANO"
	contents := map[string]string{
		"campo desconhecido": "[alerts]\ntelegram_token = \"" + pasted + "\"\n",
		"chave de backup":    "[backup]\nage_recipient = \"" + pasted + "\"\n",
		"endereço público":   "[vpn]\npublic_endpoint = \"" + pasted + " \"\n",
		"tipo errado":        "[vpn]\nlisten_port = \"" + pasted + "\"\n",
		"sintaxe":            "[vpn]\nmtu = " + pasted + "\n",
		"duração":            "[web]\nsession_idle = \"" + pasted + "\"\n",
	}
	for name, content := range contents {
		t.Run(name, func(t *testing.T) {
			_, err := parse([]byte(content), "/base")
			if err == nil {
				t.Fatal("esperado erro")
			}
			if strings.Contains(err.Error(), pasted) {
				t.Errorf("o erro repete o valor: %v", err)
			}
		})
	}
}

func TestSyntaxErrorPointsToLine(t *testing.T) {
	_, err := parse([]byte("[vpn]\nmtu = = 1\n"), "/base")
	if err == nil || !strings.Contains(err.Error(), "linha 2") {
		t.Errorf("erro = %v, esperado apontar a linha 2", err)
	}
	if _, err := parse([]byte("]\n"), "/base"); err == nil || !strings.Contains(err.Error(), "linha 1") {
		t.Errorf("erro = %v, esperado apontar a linha 1", err)
	}
}
