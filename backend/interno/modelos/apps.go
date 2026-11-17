// modelos de las apps conectadas (fase 7).
//
// los tokens no estan aqui: viven cifrados en la boveda y la conexion solo
// guarda el id del blob. un modelo que lleve el token se acaba imprimiendo en
// un log.
package modelos

import "time"

// Estados en los que puede estar una conexion.
const (
	ConexionMCP     = "mcp"
	ConexionDirecto = "directo"
	// ConexionComposio es un catalogo remoto: no es ni un servidor mcp ni una
	// api con oauth propio, sino un proveedor que ya sabe de 1500 apps y pone
	// el token y el esquema de cada herramienta por su api rest.
	ConexionComposio = "composio"
)

// Conexion es una cuenta de una app conectada.
type Conexion struct {
	ID         string     `json:"id"`
	OwnerID    string     `json:"owner_id"`
	Slug       string     `json:"slug"`
	CuentaID   string     `json:"account_id,omitempty"`
	CuentaMail string     `json:"account_email,omitempty"`
	Proveedor  string     `json:"provider_id"`
	// Endpoint y Auth solo tienen valor en un servidor mcp propio. vacio =
	// app del catalogo: su endpoint se resuelve por slug.
	Endpoint string `json:"endpoint,omitempty"`
	Auth     string `json:"auth,omitempty"`
	// Nombre es el que puso el dueno al conectar un servidor propio
	Nombre string `json:"nombre,omitempty"`
	BovedaID   *string    `json:"-"`
	Scopes     []string   `json:"scopes,omitempty"`
	Creada     time.Time  `json:"creada_en"`
	Revocada   *time.Time `json:"revocada_en,omitempty"`
	UltimoErr  string     `json:"ultimo_error,omitempty"`
}

// Viva dice si la conexion se puede usar.
func (c Conexion) Viva() bool { return c.Revocada == nil }

// EstadoOAuth es el state del callback: anti-csrf y pkce.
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

// Usable dice si el state sirve para canjear.
//
// un state de un solo uso que ya se gasto no vale dos veces, y uno viejo
// tampoco: es lo unico que protege un endpoint publico.
func (e EstadoOAuth) Usable(ahora time.Time) bool {
	return e.Usado == nil && ahora.Before(e.ExpiraEn)
}

// HerramientaDescubierta es una herramienta de un servidor mcp.
type HerramientaDescubierta struct {
	RedirectURI string
	Nombre      string
	Descripcion string
	Esquema     []byte // json
	Anotaciones []byte // json, opcional
	Actualizada time.Time
}

// Estados de un evento de app.
const (
	EventoPendiente = "pendiente"
	EventoTomado    = "tomado"
	EventoHecho     = "hecho"
)

// EventoApp es algo que llego de una app y espera turno.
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

// MetadataOAuth es lo que publica un servidor en su `.well-known`.
//
// asi no hay endpoints cableados: el proveedor los dice y se guardan por si
// algun dia cambian.
type MetadataOAuth struct {
	Issuer                string   `json:"issuer"`
	AuthorizationEndpoint string   `json:"authorization_endpoint"`
	TokenEndpoint         string   `json:"token_endpoint"`
	RegistrationEndpoint  string   `json:"registration_endpoint"`
	ScopesSupported       []string `json:"scopes_supported"`
	CodeChallengeMethods  []string `json:"code_challenge_methods_supported"`
}

// AppDelTurno es una app conectada tal como la ve el agente.
//
// solo lo que necesita para decidir: el slug para llamarla, el nombre y la
// cuenta para hablar de ella, y sus acciones. los tokens no salen nunca de la
// boveda.
type AppDelTurno struct {
	Slug         string
	Nombre       string
	Cuenta       string
	Herramientas []HerramientaDescubierta
}
