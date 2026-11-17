// catalogo de apps conectadas (§16.2).
//
// vive en codigo, no en base de datos: una app nueva es una entrada nueva, no
// un insert. eso hace que el catalogo se revise en un pull request.
//
// dos rutas conviven: `mcp` (la app publica un servidor mcp oficial, con
// descubrimiento oauth) y `directo` (la app solo tiene api rest + oauth).
// una app nunca usa las dos.
package servicios

import (
	"fmt"
	"sort"
	"strings"
)

// Transportes validos de una app.
const (
	TransporteMCP     = "mcp"
	TransporteDirecto = "directo"
)

// App es una integracion del catalogo.
type App struct {
	Slug       string
	Nombre     string
	Transporte string
	// Endpoint es la url del servidor mcp, o la base de la api si es directo
	Endpoint string
	// Scopes que se piden. en mcp los decide el descubrimiento, aqui sirven
	// de pista y para el registro dinamico
	Scopes []string
	// Motivo explica, cuando la app esta apagada, que falta. vacio = se puede
	// conectar ya. se pinta en la interfaz: un boton gris sin explicacion es
	// indistinguible de un bug
	Motivo string
	// Autorizar, Token y Revocar son los endpoints de oauth directo
	Autorizar string
	Token     string
	Revocar   string
}

// Valido comprueba que la entrada del catalogo tiene lo minimo.
//
// se valida en un test, no en ejecucion: un catalogo roto es un bug de codigo
// y tiene que verse en el pull request, no cuando alguien pulsa conectar.
func (a App) Valido() error {
	if a.Slug == "" {
		return fmt.Errorf("la app no tiene slug")
	}
	if a.Nombre == "" {
		return fmt.Errorf("%s no tiene nombre", a.Slug)
	}
	switch a.Transporte {
	case TransporteMCP:
		if a.Endpoint == "" {
			return fmt.Errorf("%s es mcp y no tiene endpoint", a.Slug)
		}
	case TransporteDirecto:
		if a.Autorizar == "" || a.Token == "" {
			return fmt.Errorf("%s es directo y le faltan autorizar/token", a.Slug)
		}
		if a.Endpoint == "" {
			return fmt.Errorf("%s es directo y no tiene endpoint", a.Slug)
		}
	default:
		return fmt.Errorf("%s tiene transporte %q, que no existe", a.Slug, a.Transporte)
	}
	return nil
}

// Catalogo son las apps de v1.
//
// las 10 de nod menos dos: `n8n` exige el servidor del dueño (no hay mcp
// publico) y `outlook` necesita registro en azure ad. las otras 8 entran.
var Catalogo = []App{
	// con servidor mcp oficial: descubrimiento oauth + registro dinamico
	{Slug: "gmail", Nombre: "Gmail", Transporte: TransporteMCP,
		Endpoint: "https://gmailmcp.googleapis.com/mcp/v1",
		Motivo: "Google todavía no abre su servidor MCP al público: pide Workspace de pago " +
			"y apuntarse a la vista previa"},
	{Slug: "notion", Nombre: "Notion", Transporte: TransporteMCP,
		Endpoint: "https://mcp.notion.com/mcp",
		Motivo:   "Notion no da credenciales sin registrar la app: falta activarlo en Rous ✨"},
	{Slug: "linear", Nombre: "Linear", Transporte: TransporteMCP,
		Endpoint: "https://mcp.linear.app/mcp",
		Motivo:   "Linear no da credenciales sin registrar la app: falta activarlo en Rous ✨"},
	{Slug: "slack", Nombre: "Slack", Transporte: TransporteMCP,
		Endpoint: "https://mcp.slack.com/mcp",
		Motivo:   "hace falta crear la app de Slack y pegar sus credenciales en el servidor"},

	// sin mcp oficial: oauth directo contra su api.
	// access_type=offline + prompt=consent son obligatorios en google: sin
	// ellos la segunda conexion no devuelve refresh_token y la integracion
	// muere a la hora
	{Slug: "googlesheets", Nombre: "Google Sheets", Transporte: TransporteDirecto,
		Endpoint:  "https://sheets.googleapis.com/v4",
		Autorizar: "https://accounts.google.com/o/oauth2/v2/auth",
		Token:     "https://oauth2.googleapis.com/token",
		Revocar:   "https://oauth2.googleapis.com/revoke",
		Scopes:    []string{"https://www.googleapis.com/auth/spreadsheets"}},
	{Slug: "googledocs", Nombre: "Google Docs", Transporte: TransporteDirecto,
		Endpoint:  "https://docs.googleapis.com/v1",
		Autorizar: "https://accounts.google.com/o/oauth2/v2/auth",
		Token:     "https://oauth2.googleapis.com/token",
		Revocar:   "https://oauth2.googleapis.com/revoke",
		Scopes:    []string{"https://www.googleapis.com/auth/documents"}},
	{Slug: "googletasks", Nombre: "Google Tasks", Transporte: TransporteDirecto,
		Endpoint:  "https://tasks.googleapis.com/tasks/v1",
		Autorizar: "https://accounts.google.com/o/oauth2/v2/auth",
		Token:     "https://oauth2.googleapis.com/token",
		Revocar:   "https://oauth2.googleapis.com/revoke",
		Scopes:    []string{"https://www.googleapis.com/auth/tasks"}},
	// calendar y drive si tienen servidor mcp, pero es de vista previa: exige
	// workspace de pago, inscripcion en el programa y no publica metadatos de
	// descubrimiento (medido: 404). con la api rest funcionan hoy y con el
	// mismo cliente oauth que sheets y docs, asi que van por la via directa.
	//
	// calendar es scope sensible y drive.file tambien: entra en la pantalla de
	// consentimiento sin auditoria. (gmail no: sus scopes son restringidos y
	// piden auditoria casa, por eso gmail sigue siendo mcp y sigue apagado.)
	{Slug: "googlecalendar", Nombre: "Google Calendar", Transporte: TransporteDirecto,
		Endpoint:  "https://www.googleapis.com/calendar/v3",
		Autorizar: "https://accounts.google.com/o/oauth2/v2/auth",
		Token:     "https://oauth2.googleapis.com/token",
		Revocar:   "https://oauth2.googleapis.com/revoke",
		Scopes:    []string{"https://www.googleapis.com/auth/calendar"}},
	{Slug: "googledrive", Nombre: "Google Drive", Transporte: TransporteDirecto,
		Endpoint:  "https://www.googleapis.com/drive/v3",
		Autorizar: "https://accounts.google.com/o/oauth2/v2/auth",
		Token:     "https://oauth2.googleapis.com/token",
		Revocar:   "https://oauth2.googleapis.com/revoke",
		// drive.file solo da acceso a lo que rous crea o a lo que el dueno le
		// abre: el drive entero pide un scope restringido y auditoria
		Scopes: []string{"https://www.googleapis.com/auth/drive.file"}},
}

// AppPorSlug busca una app del catalogo.
func AppPorSlug(slug string) (App, bool) {
	slug = strings.TrimSpace(strings.ToLower(slug))
	for _, a := range Catalogo {
		if a.Slug == slug {
			return a, true
		}
	}
	return App{}, false
}

// SlugsDelCatalogo devuelve los slugs ordenados. lo usa el prompt y el test.
func SlugsDelCatalogo() []string {
	out := make([]string, 0, len(Catalogo))
	for _, a := range Catalogo {
		out = append(out, a.Slug)
	}
	sort.Strings(out)
	return out
}
