package core

import (
	"context"
	"net/netip"
	"time"
)

// As interfaces deste arquivo são implementadas pelos pacotes do painel.

// ConnectionRecorder grava o histórico de conexões (spec 008, RF-04 e RF-05).
// Cada par tem no máximo uma conexão aberta.
type ConnectionRecorder interface {
	// Open abre uma conexão do par, iniciada em at a partir de source.
	Open(ctx context.Context, peer PeerRef, at time.Time, source netip.Addr) error
	// SourceChanged registra a mudança do IP público de origem durante a
	// conexão aberta do par.
	SourceChanged(ctx context.Context, peer PeerRef, at time.Time, source netip.Addr) error
	// Close fecha a conexão aberta do par, com os bytes do período.
	Close(ctx context.Context, peer PeerRef, at time.Time, rxBytes, txBytes int64) error
}

// AlertSink recebe os alertas gerados por qualquer parte do sistema, grava e
// cuida do envio (spec 008, RF-14 e RF-15). Quem chama preenche Kind, Target,
// Text e CreatedAt; os demais campos são do destino.
type AlertSink interface {
	Raise(ctx context.Context, alert Alert) error
}

// AuditLogger acrescenta um registro à auditoria (spec 008, RF-23). Quem chama
// preenche tudo, menos ID. Não existe operação para alterar ou apagar.
type AuditLogger interface {
	Record(ctx context.Context, entry AuditEntry) error
}

// Authenticator confere as credenciais do painel (spec 007). Toda falha de
// CheckPassword devolve ErrInvalidCredentials, qualquer que seja o motivo
// (e-mail inexistente, senha errada, conta sem papel, conta bloqueada), e leva
// o mesmo tempo (RF-11).
type Authenticator interface {
	// CheckPassword confere e-mail e senha de uma requisição vinda de source.
	CheckPassword(ctx context.Context, email, password string, source netip.Addr) (PersonID, error)
	// CheckTOTP confere o código da segunda etapa. Um código já aceito é
	// recusado (RF-07). Falha devolve ErrInvalidCredentials.
	CheckTOTP(ctx context.Context, person PersonID, code string, source netip.Addr) error
}

// SessionStore guarda as sessões do painel (spec 007, RF-15 a RF-17). O token
// é o valor do cookie: um segredo, que não pode ir para log nem auditoria.
type SessionStore interface {
	// Create abre uma sessão e devolve o token a entregar no cookie.
	Create(ctx context.Context, person PersonID, source netip.Addr, userAgent string) (token string, err error)
	// Get devolve a sessão do token e renova o último uso. Token desconhecido
	// ou sessão expirada devolve ErrNoSession.
	Get(ctx context.Context, token string) (Session, error)
	// Delete encerra a sessão do token. Encerrar sessão inexistente não é erro.
	Delete(ctx context.Context, token string) error
	// DeleteAllForPerson encerra todas as sessões da pessoa (RF-12).
	DeleteAllForPerson(ctx context.Context, person PersonID) error
}

// RoleChecker decide, a cada requisição, se a pessoa pode usar uma rota que
// exige o papel mínimo informado (spec 007, RF-19 a RF-21). Devolve nil quando
// pode e ErrForbidden quando não pode: papel menor, pessoa suspensa ou
// inexistente.
type RoleChecker interface {
	CheckRole(ctx context.Context, person PersonID, minimum Role) error
}

// Clock é o relógio injetado em tudo o que depende de tempo, para os testes
// serem determinísticos (spec 011, RNF-03). Now devolve o instante em UTC.
type Clock interface {
	Now() time.Time
}
