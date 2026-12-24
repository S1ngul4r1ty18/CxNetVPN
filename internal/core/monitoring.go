package core

import (
	"net/netip"
	"time"
)

// PeerState é o que o kernel informa sobre um par WireGuard em uma leitura
// (spec 008, RF-01). Decidir se o par está conectado é do monitor.
type PeerState struct {
	PublicKey PublicKey
	// LastHandshake é o instante do último handshake. Zero = nunca houve.
	LastHandshake time.Time
	// Endpoint é o endereço público de origem do par. Zero = desconhecido.
	Endpoint netip.AddrPort
	RxBytes  int64
	TxBytes  int64
}

// Connection é um período em que um site ou dispositivo esteve conectado
// (spec 008, RF-04).
type Connection struct {
	ID        ConnectionID
	Peer      PeerRef
	StartedAt time.Time
	// EndedAt é o fim da conexão. Zero = ainda aberta.
	EndedAt time.Time
	// SourceIP é o IP público de origem no início da conexão.
	SourceIP netip.Addr
	RxBytes  int64
	TxBytes  int64
}

// AlertKind é o tipo de um alerta (spec 008, RF-08 a RF-13).
type AlertKind string

const (
	AlertKindSiteOffline         AlertKind = "site_offline"
	AlertKindSiteBack            AlertKind = "site_back"
	AlertKindSiteUnstable        AlertKind = "site_unstable"
	AlertKindAccountLocked       AlertKind = "account_locked"
	AlertKindBackupNotPulled     AlertKind = "backup_not_pulled"
	AlertKindCertificateExpiring AlertKind = "certificate_expiring"
	AlertKindReconcileFailing    AlertKind = "reconcile_failing"
	AlertKindDiskUsage           AlertKind = "disk_usage"
)

// AlertState é o estado de envio de um alerta (spec 008, RF-14).
type AlertState string

const (
	AlertStatePending AlertState = "pending"
	AlertStateSent    AlertState = "sent"
	AlertStateFailed  AlertState = "failed"
)

// Alert é um alerta gerado e o seu estado de envio.
type Alert struct {
	ID   AlertID
	Kind AlertKind
	// Target identifica o alvo (por exemplo, o identificador do site). Fica
	// vazio nos alertas do próprio hub.
	Target string
	// Text é a mensagem. Não contém endereço IP público nem segredo
	// (spec 008, RF-16).
	Text      string
	CreatedAt time.Time
	State     AlertState
	Attempts  int
	// NextAttemptAt é quando o envio será tentado de novo. Zero = não há
	// nova tentativa marcada.
	NextAttemptAt time.Time
}

// ActorKind diz quem praticou uma ação auditada.
type ActorKind string

const (
	// ActorKindPerson: uma pessoa, pelo painel.
	ActorKindPerson ActorKind = "person"
	// ActorKindCLI: a CLI na VPS.
	ActorKindCLI ActorKind = "cli"
	// ActorKindSystem: o próprio serviço, sem ninguém pedindo (por exemplo,
	// a expiração de validade aplicada pelo reconciliador).
	ActorKindSystem ActorKind = "system"
)

// Actor é o autor de um registro de auditoria.
type Actor struct {
	Kind ActorKind
	// PersonID só é preenchido quando Kind é ActorKindPerson.
	PersonID PersonID
}

// AuditEntry é um registro de auditoria (spec 008, RF-23). Nenhum campo pode
// conter segredo. A auditoria só recebe acréscimos.
type AuditEntry struct {
	ID    AuditEntryID
	At    time.Time
	Actor Actor
	// Action é o nome estável da ação, em snake_case (por exemplo,
	// "access_expired"). Cada pacote define os nomes das ações que registra.
	Action string
	// Target identifica o alvo da ação.
	Target string
	// Before e After resumem o estado antes e depois.
	Before string
	After  string
	// SourceIP é o IP de origem da requisição. Zero quando não há (CLI,
	// sistema).
	SourceIP netip.Addr
}

// PingResult é o resultado do teste de alcance de um equipamento (spec 008,
// RF-19).
type PingResult struct {
	Target   netip.Addr
	Sent     int
	Received int
	// AvgRTT é o tempo médio das respostas. Zero quando nenhuma chegou.
	AvgRTT time.Duration
}
