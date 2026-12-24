package core

import (
	"encoding/base64"
	"fmt"
	"io"
	"log/slog"
)

// KeySize é o tamanho, em bytes, de uma chave WireGuard (Curve25519).
const KeySize = 32

// redacted é o que aparece no lugar de um segredo (chave privada, desafio de
// login) em qualquer saída.
const redacted = "[REDACTED]"

// PublicKey é a chave pública WireGuard de um par. Não é segredo: é gravada no
// banco e pode aparecer em log.
type PublicKey [KeySize]byte

// publicKeyTextLen é o tamanho do texto de uma chave: 32 bytes em base64.
const publicKeyTextLen = 44

// ParsePublicKey lê uma chave pública no formato de texto do WireGuard: base64
// padrão de 32 bytes, com exatamente 44 caracteres. Recusa espaço, quebra de
// linha e qualquer outra coisa em volta ou no meio do texto.
func ParsePublicKey(s string) (PublicKey, error) {
	var k PublicKey
	if len(s) != publicKeyTextLen {
		return k, fmt.Errorf("chave pública inválida: %d caracteres, esperado %d", len(s), publicKeyTextLen)
	}
	b, err := base64.StdEncoding.Strict().DecodeString(s)
	if err != nil {
		return k, fmt.Errorf("chave pública inválida: %w", err)
	}
	// 44 caracteres não garantem 32 bytes: o texto de 31 e o de 33 bytes têm
	// o mesmo tamanho, e o decodificador ignora quebras de linha.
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

// MarshalText faz a chave sair como texto do WireGuard em log e em JSON. Sem
// ele, o slog e o encoding/json a registrariam como uma lista de 32 números.
func (k PublicKey) MarshalText() ([]byte, error) {
	return []byte(k.String()), nil
}

// IsZero informa se a chave não foi preenchida.
func (k PublicKey) IsZero() bool {
	return k == PublicKey{}
}

// PrivateKey é a chave privada WireGuard de um site ou dispositivo. Ela existe
// só em memória, entre a geração e a entrega do script ou da configuração, e
// nunca é guardada (ADR 0005).
//
// O tipo não se revela. O único acesso ao conteúdo é Reveal.
//
// A proteção vem de o conteúdo ficar dentro de uma função, e não em um campo
// de bytes: de uma função, o fmt e qualquer outro código que imprima por
// reflexão só conseguem mostrar o endereço. Isso vale também quando a chave é
// um campo não exportado de outra estrutura, caso em que o fmt não chama os
// métodos dela. Um campo de bytes, ou um ponteiro para eles, sairia inteiro.
// Por consequência o tipo não é comparável com ==.
//
// Os métodos abaixo são defesa em profundidade e dão uma saída uniforme: a
// chave formatada, registrada pelo slog ou serializada em JSON ou texto
// aparece como "[REDACTED]", em vez de um endereço de memória. As exceções são
// os verbos %T e %p, que o fmt resolve sem consultar o tipo: mostram o nome do
// tipo e um endereço.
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

// String devolve o marcador para quem usa fmt.Stringer fora do fmt.
func (PrivateKey) String() string {
	return redacted
}

// Format devolve o marcador para todos os verbos que o fmt entrega ao tipo
// (%v, %+v, %#v, %s, %q, %x, %d e os demais). Sem ele não haveria vazamento,
// mas a saída variaria com o verbo: o marcador entre aspas, em hexadecimal ou
// trocado pelo endereço da função.
func (PrivateKey) Format(f fmt.State, _ rune) {
	_, _ = io.WriteString(f, redacted)
}

// MarshalText devolve o marcador para os formatos de texto
// (encoding.TextMarshaler).
func (PrivateKey) MarshalText() ([]byte, error) {
	return []byte(redacted), nil
}

// MarshalJSON devolve o marcador em JSON. O encoding/json já chegaria ao mesmo
// resultado por MarshalText; o método deixa o JSON independente dele.
func (PrivateKey) MarshalJSON() ([]byte, error) {
	return []byte(`"` + redacted + `"`), nil
}

// LogValue devolve o marcador ao slog antes de qualquer handler ver o valor.
func (PrivateKey) LogValue() slog.Value {
	return slog.StringValue(redacted)
}
