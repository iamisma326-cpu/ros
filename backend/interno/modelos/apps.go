package modelos

import "time"

const (
	ConexionMCP      = "mcp"
	ConexionDirecto  = "directo"
	ConexionComposio = "composio"
)

type Conexion struct {
	ID         string     `json:"id"`
	OwnerID    string     `json:"owner_id"`
	Slug       string     `json:"slug"`
	CuentaID   string     `json:"account_id,omitempty"`
	CuentaMail string     `json:"account_email,omitempty"`
	Proveedor  string     `json:"provider_id"`
	Endpoint   string     `json:"endpoint,omitempty"`
	Auth       string     `json:"auth,omitempty"`
	Nombre     string     `json:"nombre,omitempty"`
	BovedaID   *string    `json:"-"`
	Scopes     []string   `json:"scopes,omitempty"`
	Creada     time.Time  `json:"creada_en"`
	Revocada   *time.Time `json:"revocada_en,omitempty"`
	UltimoErr  string     `json:"ultimo_error,omitempty"`
}

func (c Conexion) Viva() bool { return c.Revocada == nil }

type EstadoOAuth struct {
	State       string
	OwnerID     string
	Slug        string
	RedirectURI string
	Verificador string
	Creado      time.Time
	ExpiraEn    time.Time
	Usado       *time.Time
}

func (e EstadoOAuth) Usable(ahora time.Time) bool {
	return e.Usado == nil && ahora.Before(e.ExpiraEn)
}

type HerramientaDescubierta struct {
	RedirectURI string
	Nombre      string
	Descripcion string
	Esquema     []byte
	Anotaciones []byte
	Actualizada time.Time
}

const (
	EventoPendiente = "pendiente"
	EventoTomado    = "tomado"
	EventoHecho     = "hecho"
)

type EventoApp struct {
	ID       string
	OwnerID  string
	Slug     string
	CuentaID string
	Resumen  string
	Estado   string
	Datos    []byte
	Creado   time.Time
	Tomado   *time.Time
}

type MetadataOAuth struct {
	Issuer                string   `json:"issuer"`
	AuthorizationEndpoint string   `json:"authorization_endpoint"`
	TokenEndpoint         string   `json:"token_endpoint"`
	RegistrationEndpoint  string   `json:"registration_endpoint"`
	ScopesSupported       []string `json:"scopes_supported"`
	CodeChallengeMethods  []string `json:"code_challenge_methods_supported"`
	// Lo que Rous registró como cliente en registration_endpoint. Sin
	// client_id el servidor MCP no acepta la autorización.
	ClientID     string `json:"client_id,omitempty"`
	ClientSecret string `json:"client_secret,omitempty"`
}

type AppDelTurno struct {
	Slug         string
	Nombre       string
	Cuenta       string
	Herramientas []HerramientaDescubierta
}
