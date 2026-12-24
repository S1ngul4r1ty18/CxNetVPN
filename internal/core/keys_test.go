package core

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"testing"
)

// testKeyBytes devolve bytes fixos e distintos, que não são chave de ninguém.
func testKeyBytes() [KeySize]byte {
	var b [KeySize]byte
	for i := range b {
		b[i] = byte(i*7 + 3)
	}
	return b
}

// leakForms devolve as formas em que o conteúdo da chave poderia aparecer em
// uma saída: base64, hexadecimal e a lista de bytes em decimal.
func leakForms(b [KeySize]byte) map[string]string {
	decimal := make([]string, 0, 4)
	for _, v := range b[:4] {
		decimal = append(decimal, fmt.Sprint(v))
	}
	return map[string]string{
		"base64":            NewPrivateKey(b).Reveal(),
		"hexadecimal":       hex.EncodeToString(b[:8]),
		"bytes em decimal":  strings.Join(decimal, " "),
		"bytes com vírgula": strings.Join(decimal, ","),
	}
}

func assertNoLeak(t *testing.T, where, out string, b [KeySize]byte) {
	t.Helper()
	lower := strings.ToLower(out)
	for form, secret := range leakForms(b) {
		if strings.Contains(lower, strings.ToLower(secret)) {
			t.Errorf("%s: a saída revela a chave (%s): %q", where, form, out)
		}
	}
}

type holderExported struct {
	Name string
	Key  PrivateKey
}

type holderUnexported struct {
	name string
	key  PrivateKey
}

func TestPrivateKeyRevealRoundTrip(t *testing.T) {
	b := testKeyBytes()
	k := NewPrivateKey(b)

	// Reveal entrega o formato de texto do WireGuard, que é o de uma chave
	// pública com os mesmos bytes.
	if got, want := k.Reveal(), PublicKey(b).String(); got != want {
		t.Fatalf("Reveal() = %q, esperado %q", got, want)
	}
	if k.IsZero() {
		t.Error("IsZero() = true para chave preenchida")
	}
}

func TestPrivateKeyZero(t *testing.T) {
	var k PrivateKey
	if !k.IsZero() {
		t.Error("IsZero() = false para chave vazia")
	}
	if got := k.Reveal(); got != "" {
		t.Errorf("Reveal() da chave vazia = %q, esperado vazio", got)
	}
	if got := fmt.Sprint(k); got != redacted {
		t.Errorf("chave vazia formatada = %q, esperado %q", got, redacted)
	}
}

func TestPrivateKeyIsCopiedOnCreation(t *testing.T) {
	b := testKeyBytes()
	k := NewPrivateKey(b)
	want := k.Reveal()

	b[0] ^= 0xff
	if got := k.Reveal(); got != want {
		t.Error("alterar os bytes de origem mudou a chave já criada")
	}
}

func TestPrivateKeyFormatDoesNotLeak(t *testing.T) {
	b := testKeyBytes()
	k := NewPrivateKey(b)

	verbs := []string{"%v", "%+v", "%#v", "%s", "%q", "%x", "%X", "%d", "%o", "%b", "%c", "%U", "%e", "%p", "%t"}
	values := map[string]any{
		"valor":                       k,
		"ponteiro":                    &k,
		"campo exportado":             holderExported{Name: "site-a", Key: k},
		"ponteiro de estrutura":       &holderExported{Name: "site-a", Key: k},
		"campo não exportado":         holderUnexported{name: "site-a", key: k},
		"ponteiro, campo não export.": &holderUnexported{name: "site-a", key: k},
		"fatia":                       []PrivateKey{k},
		"mapa":                        map[string]PrivateKey{"a": k},
		"interface":                   []any{k},
	}

	for name, value := range values {
		for _, verb := range verbs {
			out := fmt.Sprintf(verb, value)
			assertNoLeak(t, name+" com "+verb, out, b)
		}
	}

	// Os verbos pedidos na tarefa, sobre o valor direto, dão exatamente o
	// marcador.
	for _, verb := range []string{"%v", "%s", "%+v"} {
		if got := fmt.Sprintf(verb, k); got != redacted {
			t.Errorf("Sprintf(%q) = %q, esperado %q", verb, got, redacted)
		}
	}
	if got := k.String(); got != redacted {
		t.Errorf("String() = %q, esperado %q", got, redacted)
	}
	if got := fmt.Sprint(k) + fmt.Sprintln(k); !strings.Contains(got, redacted) {
		t.Errorf("Sprint/Sprintln = %q, esperado o marcador", got)
	}
}

func TestPrivateKeyErrorWrappingDoesNotLeak(t *testing.T) {
	b := testKeyBytes()
	k := NewPrivateKey(b)

	err := fmt.Errorf("falha ao gerar script para %v: %w", holderUnexported{key: k}, ErrPoolExhausted)
	assertNoLeak(t, "mensagem de erro", err.Error(), b)
}

func TestPrivateKeyJSONDoesNotLeak(t *testing.T) {
	b := testKeyBytes()
	k := NewPrivateKey(b)

	values := map[string]any{
		"valor":               k,
		"ponteiro":            &k,
		"campo exportado":     holderExported{Name: "site-a", Key: k},
		"campo não exportado": holderUnexported{name: "site-a", key: k},
		"fatia":               []PrivateKey{k},
		"mapa":                map[string]PrivateKey{"a": k},
	}
	for name, value := range values {
		out, err := json.Marshal(value)
		if err != nil {
			t.Fatalf("%s: json.Marshal falhou: %v", name, err)
		}
		assertNoLeak(t, "JSON de "+name, string(out), b)
	}

	out, err := json.Marshal(k)
	if err != nil {
		t.Fatalf("json.Marshal falhou: %v", err)
	}
	if want := `"` + redacted + `"`; string(out) != want {
		t.Errorf("JSON da chave = %s, esperado %s", out, want)
	}
}

func TestPrivateKeyTextDoesNotLeak(t *testing.T) {
	b := testKeyBytes()
	out, err := NewPrivateKey(b).MarshalText()
	if err != nil {
		t.Fatalf("MarshalText falhou: %v", err)
	}
	if string(out) != redacted {
		t.Errorf("MarshalText = %q, esperado %q", out, redacted)
	}
}

func TestPrivateKeySlogDoesNotLeak(t *testing.T) {
	b := testKeyBytes()
	k := NewPrivateKey(b)

	handlers := map[string]func(*bytes.Buffer) slog.Handler{
		"JSON":  func(w *bytes.Buffer) slog.Handler { return slog.NewJSONHandler(w, nil) },
		"texto": func(w *bytes.Buffer) slog.Handler { return slog.NewTextHandler(w, nil) },
	}
	for name, newHandler := range handlers {
		var buf bytes.Buffer
		logger := slog.New(newHandler(&buf))
		logger.Info("script gerado",
			"key", k,
			"pointer", &k,
			"exported", holderExported{Name: "site-a", Key: k},
			"unexported", holderUnexported{name: "site-a", key: k},
			slog.Group("group", slog.Any("key", k)),
		)
		assertNoLeak(t, "slog "+name, buf.String(), b)
		if !strings.Contains(buf.String(), redacted) {
			t.Errorf("slog %s: esperado o marcador na saída: %s", name, buf.String())
		}
	}
}

func TestPublicKeyRoundTrip(t *testing.T) {
	want := PublicKey(testKeyBytes())

	got, err := ParsePublicKey(want.String())
	if err != nil {
		t.Fatalf("ParsePublicKey falhou: %v", err)
	}
	if got != want {
		t.Errorf("ParsePublicKey(String()) = %v, esperado %v", got, want)
	}
	if want.IsZero() {
		t.Error("IsZero() = true para chave preenchida")
	}
	if !(PublicKey{}).IsZero() {
		t.Error("IsZero() = false para chave vazia")
	}
}

func TestParsePublicKeyRejectsInvalid(t *testing.T) {
	cases := map[string]string{
		"vazio":           "",
		"não é base64":    "isto não é base64!",
		"curto demais":    "AAAA",
		"longo demais":    PublicKey(testKeyBytes()).String() + "AAAA",
		"base64 de URL":   strings.NewReplacer("+", "-", "/", "_").Replace("+/+/+/+/+/+/+/+/+/+/+/+/+/+/+/+/+/+/+/+/+/8="),
		"espaço no final": PublicKey(testKeyBytes()).String() + " ",
	}
	for name, input := range cases {
		if _, err := ParsePublicKey(input); err == nil {
			t.Errorf("%s: ParsePublicKey(%q) aceitou entrada inválida", name, input)
		}
	}
}
