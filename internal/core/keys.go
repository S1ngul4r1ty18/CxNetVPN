package core

import (
	"encoding/base64"
	"fmt"
	"io"
	"log/slog"
)

// KeySize é o tamanho, em bytes, de uma chave WireGuard (Curve25519).
const KeySize = 32

// redacted é o que aparece no lugar de uma chave privada em qualquer saída.
const redacted = "[REDACTED]"

// PublicKey é a chave pública WireGuard de um par. Não é segredo: é gravada no
// banco e pode aparecer em log.
type PublicKey [KeySize]byte

// ParsePublicKey lê uma chave pública no formato de texto do WireGuard
// (base64 padrão de 32 bytes).
func ParsePublicKey(s string) (PublicKey, error) {
	var k PublicKey
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return k, fmt.Errorf("chave pública inválida: %w", err)
	}
	if len(b) != KeySize {
		return k, fmt.Errorf("chave pública inválida: %d bytes, esperado %d", len(b), KeySize)
	}
	copy(k[:], b)
	return k, nil
}

// String devolve a chave no formato de texto do WireGuard.
func (k PublicKey) String() string {
	return base64.StdEncoding.EncodeToString(k[:])
}

// IsZero informa se a chave não foi preenchida.
func (k PublicKey) IsZero() bool {
	return k == PublicKey{}
}

// PrivateKey é a chave privada WireGuard de um site ou dispositivo. Ela existe
// só em memória, entre a geração e a entrega do script ou da configuração, e
// nunca é guardada (ADR 0005).
//
// O tipo não se revela: formatado com qualquer verbo do fmt, registrado pelo
// slog ou serializado em JSON ou texto, produz sempre "[REDACTED]". O único
// acesso ao conteúdo é Reveal.
//
// O conteúdo fica dentro de uma função, e não em um campo de bytes, de
// propósito. Quando a chave é um campo não exportado de outra estrutura, o fmt
// não consegue chamar os métodos dela e imprime os campos por reflexão. De uma
// função ele só imprime o endereço, com qualquer verbo; um campo de bytes, ou
// um ponteiro para eles, sairia inteiro. Por consequência o tipo não é
// comparável com ==.
type PrivateKey struct {
	reveal func() string
}

// NewPrivateKey embrulha os bytes de uma chave privada.
func NewPrivateKey(b [KeySize]byte) PrivateKey {
	return PrivateKey{reveal: func() string {
		return base64.StdEncoding.EncodeToString(b[:])
	}}
}

// Reveal devolve a chave no formato de texto do WireGuard (base64). É o único
// ponto em que o conteúdo sai do tipo: só deve ser chamado para montar o
// script do site ou a configuração do dispositivo. O resultado não pode ir
// para log, banco nem auditoria. A chave vazia devolve texto vazio.
func (k PrivateKey) Reveal() string {
	if k.reveal == nil {
		return ""
	}
	return k.reveal()
}

// IsZero informa se a chave não foi preenchida.
func (k PrivateKey) IsZero() bool {
	return k.reveal == nil
}

// String existe para que nenhum consumidor de fmt.Stringer veja o conteúdo.
func (PrivateKey) String() string {
	return redacted
}

// Format cobre todos os verbos do fmt (%v, %+v, %#v, %s, %q, %x, %d e os
// demais), que sem ele imprimiriam o conteúdo por reflexão.
func (PrivateKey) Format(f fmt.State, _ rune) {
	_, _ = io.WriteString(f, redacted)
}

// MarshalText impede a serialização em formatos de texto (encoding.TextMarshaler).
func (PrivateKey) MarshalText() ([]byte, error) {
	return []byte(redacted), nil
}

// MarshalJSON impede a serialização em JSON.
func (PrivateKey) MarshalJSON() ([]byte, error) {
	return []byte(`"` + redacted + `"`), nil
}

// LogValue impede que o slog registre o conteúdo.
func (PrivateKey) LogValue() slog.Value {
	return slog.StringValue(redacted)
}
