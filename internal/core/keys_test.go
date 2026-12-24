package core

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"testing"
)

// Os testes deste arquivo valem para os dois tipos secretos do pacote:
// PrivateKey e LoginChallenge.

// fmtVerbs são os verbos conferidos. %T fica de fora: só mostra o nome do tipo.
var fmtVerbs = []string{
	"%v", "%+v", "%#v", "%s", "%q", "%x", "%X", "%#x", "% x", "%# x",
	"%d", "%o", "%b", "%c", "%U", "%e", "%t", "%p",
}

// testKeyBytes devolve bytes fixos e distintos, que não são chave de ninguém.
func testKeyBytes() [KeySize]byte {
	var b [KeySize]byte
	for i := range b {
		b[i] = byte(i*7 + 3)
	}
	return b
}

// testChallengeText é um texto fixo de desafio, que não vale em lugar nenhum.
const testChallengeText = "desafio-de-teste-7Qm2xVb9Lk4T"

// leakForms devolve as formas em que um segredo poderia aparecer em uma saída:
// os textos dados e as maneiras como o fmt e o encoding/json escrevem os bytes
// (em hexadecimal, como lista de números em várias bases, como caracteres).
// TestLeakFormsCatchRawSecret garante que a lista cobre todos os verbos.
func leakForms(secret []byte, texts ...string) []string {
	head := secret[:5]
	join := func(format, sep string) string {
		parts := make([]string, 0, len(head))
		for _, v := range head {
			parts = append(parts, fmt.Sprintf(format, v))
		}
		return strings.Join(parts, sep)
	}
	quoted := strconv.Quote(string(secret[:8]))

	forms := []string{
		hex.EncodeToString(secret[:8]),            // %x, %X, %#x
		join("%02x", " "),                         // % x
		join("0x%02x", " "),                       // %# x
		join("%d", " "),                           // %v, %d
		join("%d", ","),                           // JSON de um array de bytes
		join("%#x", ", "),                         // %#v
		join("%o", " "),                           // %o
		join("%b", " "),                           // %b
		join("%c", " "),                           // %c
		join("%U", " "),                           // %U
		string(secret[:8]),                        // %s
		quoted[1 : len(quoted)-1],                 // %q
		fmt.Sprintf("=%d) %%!", secret[0]),        // verbo inválido para número: %!e(uint8=3) %!e(...
		base64.StdEncoding.EncodeToString(secret), // JSON de uma fatia de bytes
	}
	return append(forms, texts...)
}

// privateKeyLeakForms são as formas em que a chave de teste poderia vazar.
func privateKeyLeakForms() []string {
	b := testKeyBytes()
	return leakForms(b[:], NewPrivateKey(b).Reveal())
}

// challengeLeakForms são as formas em que o desafio de teste poderia vazar.
func challengeLeakForms() []string {
	return leakForms([]byte(testChallengeText), testChallengeText)
}

// leakedForm devolve a forma do segredo encontrada na saída, ou vazio.
func leakedForm(out string, forms []string) string {
	lower := strings.ToLower(out)
	for _, form := range forms {
		if strings.Contains(lower, strings.ToLower(form)) {
			return form
		}
	}
	return ""
}

func assertNoLeak(t *testing.T, where, out string, forms []string) {
	t.Helper()
	if form := leakedForm(out, forms); form != "" {
		t.Errorf("%s: a saída revela o segredo (forma %q): %q", where, form, out)
	}
}

// O detector de vazamento só vale alguma coisa se reconhecer o segredo cru em
// todas as formas que o fmt e o JSON produzem. Sem isto, um verbo da lista
// poderia vazar sem ninguém perceber.
func TestLeakFormsCatchRawSecret(t *testing.T) {
	b := testKeyBytes()
	raws := map[string]struct {
		value any
		forms []string
	}{
		"array de bytes da chave": {b, privateKeyLeakForms()},
		"fatia de bytes da chave": {b[:], privateKeyLeakForms()},
		"texto do desafio":        {testChallengeText, challengeLeakForms()},
		"bytes do desafio":        {[]byte(testChallengeText), challengeLeakForms()},
	}
	for name, raw := range raws {
		for _, verb := range fmtVerbs {
			if verb == "%p" && name != "array de bytes da chave" && name != "texto do desafio" {
				continue // %p de uma fatia é só o endereço
			}
			if out := fmt.Sprintf(verb, raw.value); leakedForm(out, raw.forms) == "" {
				t.Errorf("%s com %s: o detector não reconheceu o segredo cru em %q", name, verb, out)
			}
		}
		out, err := json.Marshal(raw.value)
		if err != nil {
			t.Fatalf("%s: json.Marshal falhou: %v", name, err)
		}
		if leakedForm(string(out), raw.forms) == "" {
			t.Errorf("%s em JSON: o detector não reconheceu o segredo cru em %s", name, out)
		}
	}
}

// exportedHolder e unexportedHolder são estruturas de quem usa o pacote, com o
// segredo em um campo. No campo não exportado o fmt não chama os métodos do
// segredo e imprime por reflexão.
type exportedHolder[T any] struct {
	Name   string
	Secret T
}

type unexportedHolder[T any] struct {
	name   string
	secret T
}

// usages devolve as maneiras de um segredo chegar a uma saída.
func usages[T any](secret T) map[string]any {
	return map[string]any{
		"valor":                             secret,
		"ponteiro":                          &secret,
		"campo exportado":                   exportedHolder[T]{Name: "site-a", Secret: secret},
		"ponteiro de estrutura":             &exportedHolder[T]{Name: "site-a", Secret: secret},
		"campo não exportado":               unexportedHolder[T]{name: "site-a", secret: secret},
		"ponteiro com campo não exportado":  &unexportedHolder[T]{name: "site-a", secret: secret},
		"ponteiro em campo não exportado":   unexportedHolder[*T]{name: "site-a", secret: &secret},
		"fatia":                             []T{secret},
		"mapa":                              map[string]T{"a": secret},
		"interface":                         []any{secret},
		"estrutura dentro de mapa e fatia":  map[string][]unexportedHolder[T]{"a": {{secret: secret}}},
		"interface em campo não exportado":  unexportedHolder[any]{secret: secret},
		"estrutura em campo não exportado":  unexportedHolder[exportedHolder[T]]{secret: exportedHolder[T]{Secret: secret}},
		"estrutura em campo, por ponteiro":  &unexportedHolder[*unexportedHolder[T]]{secret: &unexportedHolder[T]{secret: secret}},
		"erro embrulhando campo não export": fmt.Errorf("falha ao gerar script para %v: %w", unexportedHolder[T]{secret: secret}, ErrPoolExhausted),
	}
}

// checkSecretDoesNotLeak confere que o segredo não aparece em fmt, JSON e slog,
// em nenhuma das maneiras de uso.
func checkSecretDoesNotLeak[T any](t *testing.T, secret T, forms []string) {
	t.Helper()

	for name, value := range usages(secret) {
		for _, verb := range fmtVerbs {
			assertNoLeak(t, name+" com "+verb, fmt.Sprintf(verb, value), forms)
		}
		assertNoLeak(t, name+" com Sprint", fmt.Sprint(value), forms)
		assertNoLeak(t, name+" com Sprintln", fmt.Sprintln(value), forms)

		if _, isErr := value.(error); !isErr {
			out, err := json.Marshal(value)
			if err != nil {
				t.Fatalf("%s: json.Marshal falhou: %v", name, err)
			}
			assertNoLeak(t, "JSON de "+name, string(out), forms)
		}

		handlers := map[string]func(*bytes.Buffer) slog.Handler{
			"JSON":  func(w *bytes.Buffer) slog.Handler { return slog.NewJSONHandler(w, nil) },
			"texto": func(w *bytes.Buffer) slog.Handler { return slog.NewTextHandler(w, nil) },
		}
		for handlerName, newHandler := range handlers {
			var buf bytes.Buffer
			slog.New(newHandler(&buf)).Info("evento", "value", value, slog.Group("group", slog.Any("value", value)))
			assertNoLeak(t, "slog "+handlerName+" de "+name, buf.String(), forms)
		}
	}
}

// checkSecretPrintsMarker confere a saída uniforme: o valor e o ponteiro dão
// exatamente o marcador em todos os verbos que o fmt entrega ao tipo, em JSON,
// em texto e no slog. Sem o método Format, este teste falha.
func checkSecretPrintsMarker[T any](t *testing.T, secret T) {
	t.Helper()

	for name, value := range map[string]any{"valor": secret, "ponteiro": &secret} {
		for _, verb := range fmtVerbs {
			if verb == "%p" {
				continue // o fmt resolve %p sem consultar o tipo
			}
			if got := fmt.Sprintf(verb, value); got != redacted {
				t.Errorf("%s: Sprintf(%q) = %q, esperado %q", name, verb, got, redacted)
			}
		}
		if got := fmt.Sprint(value); got != redacted {
			t.Errorf("%s: Sprint = %q, esperado %q", name, got, redacted)
		}

		out, err := json.Marshal(value)
		if err != nil {
			t.Fatalf("%s: json.Marshal falhou: %v", name, err)
		}
		if want := `"` + redacted + `"`; string(out) != want {
			t.Errorf("%s: JSON = %s, esperado %s", name, out, want)
		}

		var jsonLog, textLog bytes.Buffer
		slog.New(slog.NewJSONHandler(&jsonLog, nil)).Info("evento", "secret", value)
		if want := `"secret":"` + redacted + `"`; !strings.Contains(jsonLog.String(), want) {
			t.Errorf("%s: slog JSON = %s, esperado conter %s", name, jsonLog.String(), want)
		}
		slog.New(slog.NewTextHandler(&textLog, nil)).Info("evento", "secret", value)
		if want := "secret=" + redacted; !strings.Contains(textLog.String(), want) {
			t.Errorf("%s: slog texto = %s, esperado conter %s", name, textLog.String(), want)
		}
	}
}

// redactor reúne os métodos que os dois tipos secretos precisam ter. Chamá-los
// direto faz o teste deixar de compilar se um deles for removido.
type redactor interface {
	fmt.Stringer
	fmt.Formatter
	slog.LogValuer
	MarshalText() ([]byte, error)
	MarshalJSON() ([]byte, error)
}

func checkRedactorMethods(t *testing.T, secret redactor) {
	t.Helper()

	if got := secret.String(); got != redacted {
		t.Errorf("String() = %q, esperado %q", got, redacted)
	}
	if got := secret.LogValue(); got.Kind() != slog.KindString || got.String() != redacted {
		t.Errorf("LogValue() = %v, esperado o texto %q", got, redacted)
	}
	text, err := secret.MarshalText()
	if err != nil || string(text) != redacted {
		t.Errorf("MarshalText() = %q, %v; esperado %q", text, err, redacted)
	}
	js, err := secret.MarshalJSON()
	if want := `"` + redacted + `"`; err != nil || string(js) != want {
		t.Errorf("MarshalJSON() = %s, %v; esperado %s", js, err, want)
	}
}

func TestPrivateKeyDoesNotLeak(t *testing.T) {
	checkSecretDoesNotLeak(t, NewPrivateKey(testKeyBytes()), privateKeyLeakForms())
}

func TestPrivateKeyPrintsMarker(t *testing.T) {
	k := NewPrivateKey(testKeyBytes())
	checkSecretPrintsMarker(t, k)
	checkRedactorMethods(t, k)
	// A chave vazia também não é um endereço nem um valor nulo na saída.
	checkSecretPrintsMarker(t, PrivateKey{})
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

func TestLoginChallengeDoesNotLeak(t *testing.T) {
	checkSecretDoesNotLeak(t, NewLoginChallenge(testChallengeText), challengeLeakForms())
}

func TestLoginChallengePrintsMarker(t *testing.T) {
	c := NewLoginChallenge(testChallengeText)
	checkSecretPrintsMarker(t, c)
	checkRedactorMethods(t, c)
	checkSecretPrintsMarker(t, LoginChallenge{})
}

func TestLoginChallengeRevealRoundTrip(t *testing.T) {
	c := NewLoginChallenge(testChallengeText)
	if got := c.Reveal(); got != testChallengeText {
		t.Errorf("Reveal() = %q, esperado %q", got, testChallengeText)
	}
	if c.IsZero() {
		t.Error("IsZero() = true para desafio preenchido")
	}
}

func TestLoginChallengeZero(t *testing.T) {
	for name, c := range map[string]LoginChallenge{
		"valor zero":  {},
		"texto vazio": NewLoginChallenge(""),
	} {
		if !c.IsZero() {
			t.Errorf("%s: IsZero() = false", name)
		}
		if got := c.Reveal(); got != "" {
			t.Errorf("%s: Reveal() = %q, esperado vazio", name, got)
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
	valid := PublicKey(testKeyBytes()).String()
	// Chave só com bytes 0xfb e 0xff: o texto tem "+" e "/", que no base64 de
	// URL viram "-" e "_".
	var urlBytes PublicKey
	for i := range urlBytes {
		urlBytes[i] = byte(0xfb + 4*(i%2))
	}
	urlSafe := strings.NewReplacer("+", "-", "/", "_").Replace(urlBytes.String())
	if urlSafe == urlBytes.String() {
		t.Fatal("o caso de base64 de URL não difere do base64 padrão")
	}

	cases := map[string]string{
		"vazio":                         "",
		"não é base64":                  strings.Repeat("!", publicKeyTextLen),
		"curto demais":                  "AAAA",
		"longo demais":                  valid + "AAAA",
		"base64 de URL":                 urlSafe,
		"sem o preenchimento":           strings.TrimRight(valid, "="),
		"espaço no final":               valid + " ",
		"espaço no início":              " " + valid,
		"quebra de linha no final":      valid + "\n",
		"CR LF no final":                valid + "\r\n",
		"quebra de linha no meio":       valid[:20] + "\n" + valid[20:],
		"quebra no lugar de um símbolo": valid[:20] + "\n" + valid[21:],
		"CR LF no lugar de dois":        valid[:20] + "\r\n" + valid[22:],
		"bits sobrando no último bloco": valid[:42] + "B=",
		"31 bytes, com 44 caracteres":   base64.StdEncoding.EncodeToString(make([]byte, KeySize-1)),
		"33 bytes, com 44 caracteres":   base64.StdEncoding.EncodeToString(make([]byte, KeySize+1)),
		"quebras de linha no fim":       valid[:40] + "\n\n\n\n",
	}
	for name, input := range cases {
		if _, err := ParsePublicKey(input); err == nil {
			t.Errorf("%s: ParsePublicKey(%q) aceitou entrada inválida", name, input)
		}
	}
}

func TestPublicKeyIsReadableInLogsAndJSON(t *testing.T) {
	k := PublicKey(testKeyBytes())
	want := k.String()

	text, err := k.MarshalText()
	if err != nil || string(text) != want {
		t.Errorf("MarshalText() = %q, %v; esperado %q", text, err, want)
	}

	out, err := json.Marshal(struct{ Key PublicKey }{k})
	if err != nil {
		t.Fatalf("json.Marshal falhou: %v", err)
	}
	if wantJSON := `{"Key":"` + want + `"}`; string(out) != wantJSON {
		t.Errorf("JSON = %s, esperado %s", out, wantJSON)
	}

	var buf bytes.Buffer
	slog.New(slog.NewJSONHandler(&buf, nil)).Info("par criado", "key", k)
	if wantLog := `"key":"` + want + `"`; !strings.Contains(buf.String(), wantLog) {
		t.Errorf("slog JSON = %s, esperado conter %s", buf.String(), wantLog)
	}
}
