// composio: un catalogo remoto de apps en vez de una integracion por app.
//
// el catalogo de `apps_catalogo.go` exige registrar una app oauth en cada
// proveedor. esto es lo contrario: el dueno pega una clave y composio pone
// delante 1500 toolkits con su oauth ya resuelto, su esquema y su ejecucion.
//
// la forma de guardarlo es la de siempre, una conexion por cuenta autorizada,
// con lo minimo nuevo:
//
//   - `proveedor` = composio, para que el adaptador sepa que no es mcp
//   - el slug lleva el toolkit (`composio-slack`), que es de donde sale todo
//   - el token de la boveda es la clave de composio (una para todas las apps)
//   - las herramientas se guardan bajo `composio:<toolkit>`, no bajo un endpoint
//
// asi el resto del turno (herramientas sueltas, `app_tool`,
// `buscar_herramientas`, el prompt) funciona sin enterarse de que esto existe.
package servicios

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"ros/backend/interno/modelos"
)

// ComposioAPI es la version 3.1, la que tiene ejecucion por herramienta.
const ComposioAPI = "https://backend.composio.dev/api/v3.1"

// ComposioUsuario es el id con el que se autorizan las cuentas.
//
// composio cuelga cada cuenta de un `user_id` suyo; para un agente de un solo
// dueno no hay multiusuario que distinguir, pero el campo es obligatorio.
const ComposioUsuario = "ros-dueno"

// limites de una lista de herramientas de un toolkit.
const (
	maximoHerramientasDeUnToolkit = 100
	maximoCuentasComposio         = 100
)

// ErrComposio es un fallo que el dueno arregla cambiando la clave o la app.
var ErrComposio = errors.New("composio no se puede usar")

// ErrComposioClave es un fallo del formulario, no de composio: se responde 400
// para que el panel lo muestre debajo del campo y no como una caida del
// servicio.
var ErrComposioClave = fmt.Errorf("%w: revisa la clave", ErrComposio)

// SlugComposio es el slug de la app de un toolkit.
func SlugComposio(toolkit string) string {
	// los guiones bajos del toolkit se vuelven guiones: los nombres de
	// herramienta que ve el modelo son `<slug>_<accion>` y con
	// `composio-composio_search_web` el prefijo se come el nombre
	limpio := strings.ReplaceAll(strings.ToLower(strings.TrimSpace(toolkit)), "_", "-")
	// `composio_search` ya trae el prefijo: sin quitarlo la herramienta se
	// llamaria `composio-composio-search_web` y el nombre no se lee
	limpio = strings.TrimPrefix(limpio, "composio-")
	return "composio-" + limpio
}

// aliasDeToolkit rearma el slug real de un toolkit cuando el visible lo pierde.
//
// el nombre que ve el modelo se acorta, pero ejecutar necesita el slug exacto
// de composio (`COMPOSIO_SEARCH_WEB`), y de ahi sale el prefijo.
var aliasDeToolkit = map[string]string{
	"search": "composio_search",
}

// ToolkitDeSlug saca el toolkit de un slug nuestro. "" si no es de composio.
func ToolkitDeSlug(slug string) string {
	if !strings.HasPrefix(slug, "composio-") {
		return ""
	}
	// el camino de vuelta: es lo que encuentra las herramientas guardadas
	base := strings.ReplaceAll(strings.TrimPrefix(slug, "composio-"), "-", "_")
	if real, hay := aliasDeToolkit[base]; hay {
		return real
	}
	return base
}

// ClaveDeToolkit es donde se guardan las herramientas de un toolkit.
//
// no es una url: `app_tools` solo necesita una clave estable, y aqui no hay
// endpoint al que apuntar. el prefijo evita chocar con un endpoint real.
func ClaveDeToolkit(toolkit string) string {
	return "composio:" + strings.ToLower(strings.TrimSpace(toolkit))
}

// EsComposio dice si una conexion viene de este catalogo.
func EsComposio(c modelos.Conexion) bool {
	return c.Proveedor == modelos.ConexionComposio
}

// claveDeComposio valida la forma de la clave antes de gastar una peticion.
//
// las claves de composio empiezan por `ak_`; una de otro sitio (una `ck_` de
// consumer, por ejemplo) da 401 y el dueno acaba buscando el fallo en ros.
func claveDeComposio(crudo string) (string, error) {
	clave := strings.TrimSpace(crudo)
	if clave == "" {
		return "", fmt.Errorf("%w: falta la clave", ErrComposioClave)
	}
	if !strings.HasPrefix(clave, "ak_") {
		return "", fmt.Errorf(
			"%w: la clave tiene que empezar por ak_ (una de consumer, ck_, no sirve aquí)",
			ErrComposioClave)
	}
	return clave, nil
}

// ConectarComposio guarda la clave y da de alta las apps ya autorizadas.
//
// es idempotente: se puede llamar otra vez despues de autorizar una app nueva
// y solo añade lo que falte. cada cuenta activa se guarda como una conexion.
func (s *ServicioApps) ConectarComposio(ctx context.Context, ownerID, apiKey string,
	callbackURL string) ([]modelos.Conexion, error) {

	if !s.Boveda.Configurada() {
		return nil, ErrBovedaSinClave
	}
	clave, err := claveDeComposio(apiKey)
	if err != nil {
		return nil, err
	}
	if _, err := s.composioPedir(ctx, clave, http.MethodGet, "/toolkits?limit=1", nil); err != nil {
		return nil, err
	}

	crudo, err := s.composioPedir(ctx, clave, http.MethodGet,
		fmt.Sprintf("/connected_accounts?limit=%d", maximoCuentasComposio), nil)
	if err != nil {
		return nil, err
	}
	var cuentas struct {
		Items []cuentaComposio `json:"items"`
	}
	if err := json.Unmarshal(crudo, &cuentas); err != nil {
		return nil, fmt.Errorf("%w: no entiendo la lista de cuentas", ErrComposio)
	}

	out := make([]modelos.Conexion, 0, len(cuentas.Items))
	for _, cuenta := range cuentas.Items {
		// una cuenta a medias no se ofrece: el agente la veria y fallaria
		if !cuenta.Activa() {
			continue
		}
		toolkit := strings.ToLower(strings.TrimSpace(cuenta.Toolkit.Slug))
		if toolkit == "" || cuenta.ID == "" {
			continue
		}
		conexion, err := s.guardarToolkitComposio(ctx, ownerID, clave, toolkit, cuenta)
		if err != nil {
			return out, err
		}
		out = append(out, conexion)
	}
	return out, nil
}

// ConectarComposioSinAuth registra un toolkit que no pide autorizacion.
//
// `composio_search` es el caso que importa: 21 acciones de busqueda (web,
// noticias, finanzas, scholar, imagenes, lector de paginas) sin cuenta, sin
// clave aparte y sin que el dueno autorice nada. es la forma de que el agente
// busque en internet hoy mismo.
//
// se comprueba contra la api que de verdad no pide auth: si el toolkit
// necesitara una cuenta, registrarlo daria un boton que revienta al pulsarlo.
func (s *ServicioApps) ConectarComposioSinAuth(ctx context.Context, ownerID, apiKey,
	toolkit string) (modelos.Conexion, error) {

	if !s.Boveda.Configurada() {
		return modelos.Conexion{}, ErrBovedaSinClave
	}
	clave, err := claveDeComposio(apiKey)
	if err != nil {
		return modelos.Conexion{}, err
	}
	toolkit = strings.ToLower(strings.TrimSpace(toolkit))
	if toolkit == "" || len(toolkit) > 60 {
		return modelos.Conexion{}, fmt.Errorf("%w: dime qué app quieres conectar", ErrComposio)
	}

	libre, err := s.toolkitSinAuth(ctx, clave, toolkit)
	if err != nil {
		return modelos.Conexion{}, err
	}
	if !libre {
		return modelos.Conexion{}, fmt.Errorf(
			"%w: %s pide que el dueño autorice una cuenta; usa el enlace", ErrComposio, toolkit)
	}

	// no hay cuenta de composio que guardar: la fila se ata al toolkit. el
	// prefijo evita que dos toolkits sin auth se pisen (la llave es
	// owner+provider+account_id)
	return s.guardarToolkitComposio(ctx, ownerID, clave, toolkit, cuentaComposio{
		ID: "sin-autorizacion:" + toolkit,
	})
}

// toolkitSinAuth dice si un toolkit funciona sin que nadie autorice nada.
//
// se pide la lista entera y no `?slug=`: para el mismo toolkit la api contesta
// cosas distintas segun el filtro (`composio_search` sale con `no_auth: true`
// en la lista y `OAUTH2` cuando se pide por slug), y la que dice la verdad es
// la lista: ejecutar sin cuenta funciona.
func (s *ServicioApps) toolkitSinAuth(ctx context.Context, clave, toolkit string) (bool, error) {
	crudo, err := s.composioPedir(ctx, clave, http.MethodGet, "/toolkits?limit=1000", nil)
	if err != nil {
		return false, err
	}
	var lista struct {
		Items []struct {
			Slug      string   `json:"slug"`
			AuthModos []string `json:"auth_schemes"`
			SinAuth   bool     `json:"no_auth"`
		} `json:"items"`
	}
	if err := json.Unmarshal(crudo, &lista); err != nil {
		return false, fmt.Errorf("%w: no entiendo la lista de toolkits", ErrComposio)
	}
	for _, t := range lista.Items {
		// el filtro de la api no siempre filtra: se comprueba aqui
		if !strings.EqualFold(t.Slug, toolkit) {
			continue
		}
		if t.SinAuth {
			return true, nil
		}
		for _, modo := range t.AuthModos {
			if strings.EqualFold(modo, "NO_AUTH") {
				return true, nil
			}
		}
		return false, nil
	}
	return false, fmt.Errorf("%w: composio no conoce la app %q", ErrComposio, toolkit)
}

// EnlazarComposio devuelve la url para autorizar un toolkit.
//
// la autorizacion la hace el dueno en su navegador, como cualquier oauth: lo
// unico que puede hacer ros es darle el enlace bueno. reusa la auth config del
// toolkit si ya existe para no llenar el panel de composio de duplicados.
func (s *ServicioApps) EnlazarComposio(ctx context.Context, ownerID, apiKey, toolkit,
	callbackURL string) (string, error) {

	if !s.Boveda.Configurada() {
		return "", ErrBovedaSinClave
	}
	clave, err := claveDeComposio(apiKey)
	if err != nil {
		return "", err
	}
	toolkit = strings.ToLower(strings.TrimSpace(toolkit))
	if toolkit == "" || len(toolkit) > 60 {
		return "", fmt.Errorf("%w: dime qué app quieres conectar", ErrComposio)
	}

	authConfigID, err := s.authConfigDeComposio(ctx, clave, toolkit)
	if err != nil {
		return "", err
	}

	// la url de vuelta es opcional para composio, pero sin ella el dueno acaba
	// en una pagina suya sin saber que hacer; con ella vuelve al panel
	cuerpo := map[string]any{
		"user_id":        ComposioUsuario,
		"auth_config_id": authConfigID,
	}
	if strings.TrimSpace(callbackURL) != "" {
		cuerpo["callback_url"] = callbackURL
	}

	crudo, err := s.composioPedir(ctx, clave, http.MethodPost, "/connected_accounts/link", cuerpo)
	if err != nil {
		return "", err
	}
	var respuesta struct {
		RedirectURL string `json:"redirect_url"`
	}
	if err := json.Unmarshal(crudo, &respuesta); err != nil || respuesta.RedirectURL == "" {
		return "", fmt.Errorf("%w: composio no devolvió un enlace", ErrComposio)
	}
	if !strings.HasPrefix(respuesta.RedirectURL, "https://") {
		return "", fmt.Errorf("%w: el enlace no es https", ErrComposio)
	}
	return respuesta.RedirectURL, nil
}

// authConfigDeComposio encuentra o crea la configuracion de auth de un toolkit.
func (s *ServicioApps) authConfigDeComposio(ctx context.Context, clave, toolkit string) (string, error) {
	crudo, err := s.composioPedir(ctx, clave, http.MethodGet,
		fmt.Sprintf("/auth_configs?toolkit_slug=%s&limit=20", toolkit), nil)
	if err == nil {
		var lista struct {
			Items []struct {
				ID      string `json:"id"`
				Toolkit struct {
					Slug string `json:"slug"`
				} `json:"toolkit"`
			} `json:"items"`
		}
		if json.Unmarshal(crudo, &lista) == nil {
			for _, a := range lista.Items {
				// el filtro de la api no siempre filtra (devuelve todo), asi que
				// se comprueba tambien aqui antes de usar una config ajena
				if a.ID != "" && strings.EqualFold(a.Toolkit.Slug, toolkit) {
					return a.ID, nil
				}
			}
		}
	}

	creado, err := s.composioPedir(ctx, clave, http.MethodPost, "/auth_configs", map[string]any{
		"toolkit":     map[string]any{"slug": toolkit},
		"auth_config": map[string]any{"type": "use_composio_managed_auth", "name": nombreDeToolkit(toolkit)},
	})
	if err != nil {
		return "", err
	}
	var respuesta struct {
		AuthConfig struct {
			ID string `json:"id"`
		} `json:"auth_config"`
	}
	if err := json.Unmarshal(creado, &respuesta); err != nil || respuesta.AuthConfig.ID == "" {
		return "", fmt.Errorf("%w: no pude crear la configuración de %s", ErrComposio, toolkit)
	}
	return respuesta.AuthConfig.ID, nil
}

// EjecutarComposio corre una herramienta con la cuenta autorizada.
//
// el nombre que ve el modelo es la accion suelta (`enviar_mensaje`); composio
// espera el slug completo (`SLACK_SEND_MESSAGE`), asi que se rearma aqui.
func (s *ServicioApps) EjecutarComposio(ctx context.Context, apiKey, toolkit, cuentaID,
	herramienta string, argumentos map[string]any) (string, error) {

	clave, err := claveDeComposio(apiKey)
	if err != nil {
		return "", err
	}
	if argumentos == nil {
		argumentos = map[string]any{}
	}

	slug := strings.ToUpper(toolkit) + "_" + strings.ToUpper(herramienta)
	cuerpo := map[string]any{
		"version":   "latest",
		"arguments": argumentos,
	}
	if cuentaID != "" {
		cuerpo["connected_account_id"] = cuentaID
	}
	cuerpo["user_id"] = ComposioUsuario

	salida, err := s.composioPedir(ctx, clave, http.MethodPost, "/tools/execute/"+slug, cuerpo)
	if err != nil && cuentaID != "" && strings.Contains(err.Error(), "connected_account_id") {
		// algunas cuentas solo aceptan user_id; se reintenta una vez sin el
		borrado := map[string]any{"version": "latest", "arguments": argumentos, "user_id": ComposioUsuario}
		salida, err = s.composioPedir(ctx, clave, http.MethodPost, "/tools/execute/"+slug, borrado)
	}
	if err != nil {
		return "", err
	}
	return resultadoDeComposio(salida), nil
}

// composioPedir habla con la api y traduce sus errores a algo legible.
func (s *ServicioApps) composioPedir(ctx context.Context, clave, metodo, ruta string,
	cuerpo any) ([]byte, error) {

	base := s.ComposioBase
	if base == "" {
		base = ComposioAPI
	}

	var lector io.Reader
	if cuerpo != nil {
		datos, err := json.Marshal(cuerpo)
		if err != nil {
			return nil, err
		}
		lector = bytes.NewReader(datos)
	}

	peticion, err := http.NewRequestWithContext(ctx, metodo, strings.TrimRight(base, "/")+ruta, lector)
	if err != nil {
		return nil, fmt.Errorf("%w: no pude armar la petición", ErrComposio)
	}
	peticion.Header.Set("x-api-key", clave)
	peticion.Header.Set("Content-Type", "application/json")

	respuesta, err := s.http().Do(peticion)
	if err != nil {
		return nil, fmt.Errorf("%w: no respondió: %v", ErrComposio, recortar(err.Error(), 120))
	}
	defer respuesta.Body.Close()

	datos, err := io.ReadAll(io.LimitReader(respuesta.Body, 4<<20))
	if err != nil {
		return nil, fmt.Errorf("%w: la respuesta se cortó", ErrComposio)
	}
	if respuesta.StatusCode >= 200 && respuesta.StatusCode <= 299 {
		return datos, nil
	}
	mismo := motivoDeComposio(respuesta.StatusCode, datos)
	if respuesta.StatusCode == http.StatusUnauthorized || respuesta.StatusCode == http.StatusForbidden {
		// decir “la clave no vale” evita que el dueño busque el fallo en ros
		return nil, fmt.Errorf("%w: la clave de composio no vale (%s)", ErrComposio, mismo)
	}
	return nil, fmt.Errorf("%w: %s", ErrComposio, mismo)
}

// motivoDeComposio saca el mensaje del error sin volcar el json entero.
func motivoDeComposio(estado int, datos []byte) string {
	var cuerpo struct {
		Error struct {
			Message      string `json:"message"`
			SuggestedFix string `json:"suggested_fix"`
		} `json:"error"`
	}
	if json.Unmarshal(datos, &cuerpo) == nil && cuerpo.Error.Message != "" {
		motivo := cuerpo.Error.Message
		if cuerpo.Error.SuggestedFix != "" {
			motivo += " — " + cuerpo.Error.SuggestedFix
		}
		return recortar(motivo, 240)
	}
	if estado == http.StatusUnauthorized || estado == http.StatusForbidden {
		return "la clave no vale"
	}
	return "error " + http.StatusText(estado)
}

// resultadoDeComposio deja el texto que le sirve al modelo.
//
// la respuesta envuelve lo util en `data` y puede traer `successful: false`
// con el error al lado: devolver el sobre entero gasta tokens en nada.
func resultadoDeComposio(datos []byte) string {
	var sobre struct {
		Data       json.RawMessage `json:"data"`
		Successful *bool           `json:"successful"`
		Error      *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(datos, &sobre) != nil {
		return recortar(string(datos), 8000)
	}
	if sobre.Error != nil && sobre.Error.Message != "" {
		return recortar("error: "+sobre.Error.Message, 1000)
	}
	if sobre.Successful != nil && !*sobre.Successful {
		return recortar("la herramienta no se ejecutó", 1000)
	}
	if len(sobre.Data) > 0 && string(sobre.Data) != "null" {
		return recortar(string(sobre.Data), 8000)
	}
	return recortar(string(datos), 8000)
}

// guardarToolkitComposio deja una cuenta autorizada como una app del turno.
func (s *ServicioApps) guardarToolkitComposio(ctx context.Context, ownerID, clave,
	toolkit string, cuenta cuentaComposio) (modelos.Conexion, error) {

	herramientas, err := s.herramientasDeComposio(ctx, clave, toolkit)
	if err != nil {
		return modelos.Conexion{}, err
	}
	if len(herramientas) == 0 {
		// sin herramientas la app no sirve para nada y el agente la veria vacia
		return modelos.Conexion{}, fmt.Errorf("%w: %s no expone ninguna herramienta", ErrComposio, toolkit)
	}

	claro, err := json.Marshal(Tokens{AccessToken: clave, TokenType: AuthAPIKey})
	if err != nil {
		return modelos.Conexion{}, err
	}
	blob, err := s.Boveda.Sellar(claro)
	if err != nil {
		return modelos.Conexion{}, fmt.Errorf("no pude cifrar la clave: %w", err)
	}

	slug := SlugComposio(toolkit)
	bovedaID, err := s.Almacen.GuardarEnBoveda(ctx, ownerID, slug+":"+ownerID, blob)
	if err != nil {
		return modelos.Conexion{}, err
	}

	conexion, err := s.Almacen.GuardarConexion(ctx, modelos.Conexion{
		OwnerID:   ownerID,
		Slug:      slug,
		Proveedor: modelos.ConexionComposio,
		// la cuenta de composio es la llave: dos cuentas del mismo slack son
		// dos filas, no una que se pisa
		CuentaID:   cuenta.ID,
		CuentaMail: cuenta.Cuenta,
		Nombre:     nombreDeToolkit(toolkit),
		BovedaID:   &bovedaID,
		Auth:       AuthAPIKey,
	})
	if err != nil {
		return modelos.Conexion{}, err
	}

	// guardar ahora evita pedirlas en el primer turno, que es justo cuando el
	// dueno esta mirando si funciono
	if err := s.Almacen.GuardarHerramientas(ctx, ClaveDeToolkit(toolkit), herramientas); err != nil {
		AvisarEndpointRechazado(ClaveDeToolkit(toolkit), err)
	}
	return conexion, nil
}

// herramientasDeComposio lista lo que expone un toolkit.
//
// el nombre se guarda sin el prefijo del toolkit (`SLACK_SEND_MESSAGE` ->
// `send_message`): el modelo ya sabe en que app esta, y el prefijo triplica el
// largo de cada nombre de herramienta sin aportar nada.
func (s *ServicioApps) herramientasDeComposio(ctx context.Context, clave, toolkit string) (
	[]modelos.HerramientaDescubierta, error) {

	crudo, err := s.composioPedir(ctx, clave, http.MethodGet,
		fmt.Sprintf("/tools?toolkit_slug=%s&limit=%d", toolkit, maximoHerramientasDeUnToolkit), nil)
	if err != nil {
		return nil, err
	}
	var lista struct {
		Items []struct {
			Slug            string          `json:"slug"`
			Name            string          `json:"name"`
			Description     string          `json:"description"`
			InputParameters json.RawMessage `json:"input_parameters"`
		} `json:"items"`
	}
	if err := json.Unmarshal(crudo, &lista); err != nil {
		return nil, fmt.Errorf("%w: no entiendo las herramientas de %s", ErrComposio, toolkit)
	}

	out := make([]modelos.HerramientaDescubierta, 0, len(lista.Items))
	for _, h := range lista.Items {
		nombre := accionDeSlugComposio(toolkit, h.Slug)
		if nombre == "" {
			continue
		}
		descripcion := strings.TrimSpace(h.Description)
		if descripcion == "" {
			descripcion = strings.TrimSpace(h.Name)
		}
		esquema := h.InputParameters
		if len(esquema) == 0 {
			esquema = json.RawMessage(`{"type":"object","properties":{}}`)
		}
		out = append(out, modelos.HerramientaDescubierta{
			Nombre:      nombre,
			Descripcion: recortar(descripcion, 400),
			Esquema:     esquema,
		})
	}
	return out, nil
}

// accionDeSlugComposio quita el prefijo del toolkit y pasa a minusculas.
func accionDeSlugComposio(toolkit, slug string) string {
	prefijo := strings.ToUpper(toolkit) + "_"
	accion := strings.TrimSpace(slug)
	if strings.HasPrefix(strings.ToUpper(accion), prefijo) {
		accion = accion[len(prefijo):]
	}
	return strings.ToLower(strings.TrimSpace(accion))
}

// nombreDeToolkit pone bonito el slug de un toolkit.
func nombreDeToolkit(toolkit string) string {
	if toolkit == "" {
		return "composio"
	}
	palabras := strings.FieldsFunc(toolkit, func(r rune) bool { return r == '_' || r == '-' })
	for i, p := range palabras {
		palabras[i] = strings.ToUpper(p[:1]) + p[1:]
	}
	return strings.Join(palabras, " ")
}

// cuentaComposio es una cuenta autorizada tal como la devuelve la api.
type cuentaComposio struct {
	ID      string `json:"id"`
	Status  string `json:"status"`
	UserID  string `json:"user_id"`
	Cuenta  string `json:"account_email"`
	Toolkit struct {
		Slug string `json:"slug"`
		Name string `json:"name"`
	} `json:"toolkit"`
}

// Activa dice si la cuenta ya se puede usar.
func (c cuentaComposio) Activa() bool {
	return strings.EqualFold(strings.TrimSpace(c.Status), "ACTIVE")
}
