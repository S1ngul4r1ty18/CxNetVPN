package core

import (
	"fmt"
	"io"
	"log/slog"
)

// LoginChallenge é a prova de que a etapa da senha de um login foi cumprida.
// Authenticator.CheckPassword emite o desafio, e Authenticator.CheckTOTP só
// conclui o login de quem apresenta um desafio emitido por ele. É o que liga
// as duas etapas (spec 007, RF-06): a segunda nunca recebe um identificador de
// pessoa escolhido por quem chama.
//
// O conteúdo é um texto aleatório, sem relação com a pessoa: não carrega nem
// deriva de PersonID, e-mail ou qualquer dado do cadastro. Um desafio montado
// por quem chama, a partir do que for, não corresponde a nenhum emitido, e
// CheckTOTP o recusa.
//
// O desafio é um segredo de vida curta. O único acesso ao conteúdo é Reveal,
// e o tipo segue a mesma disciplina de PrivateKey: o conteúdo fica dentro de
// uma função, e formatado, registrado pelo slog ou serializado em JSON ou
// texto aparece como "[REDACTED]" (com as mesmas exceções de %T e %p).
type LoginChallenge struct {
	reveal func() string
}

// NewLoginChallenge embrulha o texto de um desafio. Serve à implementação de
// Authenticator, ao emitir, e ao painel, ao receber de volta do navegador o
// texto que entregou na primeira etapa. Texto vazio resulta no desafio vazio.
func NewLoginChallenge(text string) LoginChallenge {
	if text == "" {
		return LoginChallenge{}
	}
	return LoginChallenge{reveal: func() string { return text }}
}

// Reveal devolve o texto do desafio. Só deve ser chamado para entregá-lo ao
// navegador entre as duas etapas e, na implementação de Authenticator, para
// conferi-lo. O resultado não pode ir para log, URL nem auditoria. O desafio
// vazio devolve texto vazio.
func (c LoginChallenge) Reveal() string {
	if c.reveal == nil {
		return ""
	}
	return c.reveal()
}

// IsZero informa se o desafio não foi preenchido.
func (c LoginChallenge) IsZero() bool {
	return c.reveal == nil
}

// String devolve o marcador para quem usa fmt.Stringer fora do fmt.
func (LoginChallenge) String() string {
	return redacted
}

// Format devolve o marcador para todos os verbos que o fmt entrega ao tipo.
func (LoginChallenge) Format(f fmt.State, _ rune) {
	_, _ = io.WriteString(f, redacted)
}

// MarshalText devolve o marcador para os formatos de texto.
func (LoginChallenge) MarshalText() ([]byte, error) {
	return []byte(redacted), nil
}

// MarshalJSON devolve o marcador em JSON.
func (LoginChallenge) MarshalJSON() ([]byte, error) {
	return []byte(`"` + redacted + `"`), nil
}

// LogValue devolve o marcador ao slog antes de qualquer handler ver o valor.
func (LoginChallenge) LogValue() slog.Value {
	return slog.StringValue(redacted)
}
