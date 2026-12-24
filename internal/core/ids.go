package core

// Identificadores das entidades. São texto opaco atribuído pelo banco; para as
// entidades que aparecem em URL, é o ULID público (spec 007, RF-27).
type (
	SiteID        string
	SiteNetworkID string
	EquipmentID   string
	SiteGroupID   string
	TeamID        string
	PersonID      string
	DeviceID      string
	AllowedIPID   string
	SessionID     string
	ConnectionID  string
	AlertID       string
	AuditEntryID  string
)

// PeerKind diz se um par WireGuard é um site ou um dispositivo.
type PeerKind string

const (
	PeerKindSite   PeerKind = "site"
	PeerKindDevice PeerKind = "device"
)

// PeerRef identifica um par WireGuard pelo cadastro: o tipo e o identificador
// do site ou do dispositivo. É comparável e serve de chave de mapa.
type PeerRef struct {
	Kind PeerKind
	ID   string
}

// SitePeer devolve a referência de par de um site.
func SitePeer(id SiteID) PeerRef {
	return PeerRef{Kind: PeerKindSite, ID: string(id)}
}

// DevicePeer devolve a referência de par de um dispositivo.
func DevicePeer(id DeviceID) PeerRef {
	return PeerRef{Kind: PeerKindDevice, ID: string(id)}
}
