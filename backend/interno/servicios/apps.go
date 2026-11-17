// el servicio de apps conectadas: orquesta catalogo, oauth y boveda.
//
// la fase 7 tiene dos rutas (§16.1): `mcp` (servidor mcp oficial con
// descubrimiento oauth) y `directo` (api rest con oauth propio). este archivo
// lleva lo comun a las dos: crear el state, armar la url de autorizacion,
// canjear el codigo, guardar cifrado y revocar.
//
// lo que NO hace: hablar con el servidor mcp. eso es el paso siguiente.
package servicios

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"ros/backend/interno/modelos"
	"ros/backend/interno/repositorios"
)

// ErrAppSinConfigurar se devuelve cuando falta el client id/secret de una app.
var ErrAppSinConfigurar = errors.New("esa app no tiene credenciales configuradas")

// Credenciales son las de una app en el proveedor.
//
// van en el entorno, NUNCA en la base: un client_secret en Neon es un secreto
// filtrado en el primer pg_dump.
type Credenciales struct {
	ClienteID      string
	ClienteSecreto string
}

// ProveedorDeCredenciales resuelve las credenciales de una app.
type ProveedorDeCredenciales interface {
	CredencialesDe(slug string) (Credenciales, bool)
}

// Tokens es lo que se guarda cifrado en la boveda.
type Tokens struct {
	AccessToken  string    `json:"access_token"`
	RefreshToken string    `json:"refresh_token,omitempty"`
	TokenType    string    `json:"token_type,omitempty"`
	Scopes       []string  `json:"scope,omitempty"`
	ExpiraEn     time.Time `json:"expira_en,omitempty"`
}

// Vencido dice si el access token ya no vale.
//
// se da un minuto de margen: un token que vence mientras se usa da un 401 que
// se ve como "integracion rota" cuando solo habia que renovar.
func (t Tokens) Vencido(ahora time.Time) bool {
	if t.ExpiraEn.IsZero() {
		// un proveedor que no manda vencimiento se asume largo: se renovara
		// cuando falle, no antes
		return false
	}
	return ahora.Add(time.Minute).After(t.ExpiraEn)
}

// AlmacenApps es lo que el servicio necesita del repositorio.
type AlmacenApps interface {
	GuardarEnBoveda(ctx context.Context, ownerID, etiqueta string, blob []byte) (string, error)
	LeerBoveda(ctx context.Context, id string) ([]byte, error)
	ActualizarBoveda(ctx context.Context, id string, blob []byte) error
	BorrarBoveda(ctx context.Context, id string) error

	GuardarConexion(ctx context.Context, c modelos.Conexion) (modelos.Conexion, error)
	ConexionesDe(ctx context.Context, ownerID, slug string) ([]modelos.Conexion, error)
	ConexionDeUno(ctx context.Context, ownerID, slug string) (modelos.Conexion, error)
	MarcarError(ctx context.Context, id, motivo string) error
	RevocarConexion(ctx context.Context, ownerID, slug string) (string, error)
	RevocarConexionPorID(ctx context.Context, ownerID, id string) (string, error)
	GuardarConexionPropia(ctx context.Context, c modelos.Conexion) (modelos.Conexion, error)

	CrearEstado(ctx context.Context, e modelos.EstadoOAuth) error
	ConsumirEstado(ctx context.Context, state string) (modelos.EstadoOAuth, error)

	GuardarMetadataOAuth(ctx context.Context, endpoint string, m modelos.MetadataOAuth) error
	MetadataOAuthDe(ctx context.Context, endpoint string) (modelos.MetadataOAuth, error)

	GuardarHerramientas(ctx context.Context, redirectURI string, hs []modelos.HerramientaDescubierta) error
	HerramientasDe(ctx context.Context, redirectURI string) ([]modelos.HerramientaDescubierta, error)
}

// ServicioApps conecta y desconecta apps.
type ServicioApps struct {
	Almacen AlmacenApps
	Boveda  *Boveda
	Creds   ProveedorDeCredenciales
	// CallbackURL es la url publica a la que vuelve el proveedor
	CallbackURL string
	// HTTP permite sustituir el cliente en pruebas. nil = uno con timeout
	HTTP *http.Client
	// Ahora permite fijar el reloj en pruebas
	Ahora func() time.Time
	// MCP habla con los servidores remotos. nil = uno normal
	MCP *ClienteMCP
	// Herramientas lista lo que expone un servidor mcp. nil = no descubrir
	Herramientas func(ctx context.Context, endpoint, token string) ([]modelos.HerramientaDescubierta, error)
	// PermitirEndpointPrivado salta el filtro ssrf. SOLO para pruebas: en
	// produccion un catalogo manipulado apuntando a 127.0.0.1 es exactamente
	// lo que §16.4 prohibe, asi que esto va apagado y no se lee del entorno
	PermitirEndpointPrivado bool
	// ComposioBase permite apuntar a un servidor de prueba. vacio = ComposioAPI
	ComposioBase string
}

func (s *ServicioApps) ahora() time.Time {
	if s.Ahora != nil {
		return s.Ahora()
	}
	return time.Now()
}

func (s *ServicioApps) http() *http.Client {
	if s.HTTP != nil {
		return s.HTTP
	}
	// un timeout corto: un proveedor colgado no puede bloquear el turno
	return &http.Client{Timeout: 20 * time.Second}
}

// Listar devuelve el catalogo con su estado de conexion.
func (s *ServicioApps) Listar(ctx context.Context, ownerID string) ([]EstadoDeApp, error) {
	conexiones, err := s.Almacen.ConexionesDe(ctx, ownerID, "")
	if err != nil {
		return nil, err
	}
	porSlug := map[string]modelos.Conexion{}
	for _, c := range conexiones {
		porSlug[c.Slug] = c
	}

	out := make([]EstadoDeApp, 0, len(Catalogo))
	vistos := make(map[string]bool, len(porSlug))
	for _, a := range Catalogo {
		e := EstadoDeApp{App: a}
		if c, ok := porSlug[a.Slug]; ok {
			e.Conectada = true
			e.Cuenta = c.CuentaMail
			e.UltimoError = c.UltimoErr
			e.ConexionID = c.ID
			vistos[c.Slug] = true
		}
		e.Configurada = s.credsDe(a.Slug) != nil
		out = append(out, e)
	}

	// los servidores mcp propios no estan en el catalogo: si no se añaden aqui
	// la pantalla los esconde y el dueno cree que no se guardaron
	for _, c := range conexiones {
		if vistos[c.Slug] || c.Endpoint == "" {
			continue
		}
		out = append(out, EstadoDeApp{
			App: App{
				Slug:       c.Slug,
				Nombre:     primerNombre(c.Nombre, c.Slug),
				Transporte: TransporteMCP,
				Endpoint:   c.Endpoint,
			},
			Conectada:   true,
			Configurada: true,
			Cuenta:      c.CuentaMail,
			UltimoError: c.UltimoErr,
			ConexionID:  c.ID,
		})
	}

	// las apps de composio llegan ya autorizadas desde su panel, sin endpoint
	// que enseñar: si no se añaden aqui no hay forma de verlas ni de apagarlas
	for _, c := range conexiones {
		if vistos[c.Slug] || !EsComposio(c) {
			continue
		}
		out = append(out, EstadoDeApp{
			App: App{
				Slug:       c.Slug,
				Nombre:     primerNombre(c.Nombre, nombreDeToolkit(ToolkitDeSlug(c.Slug))),
				Transporte: TransporteMCP,
			},
			Conectada:   true,
			Configurada: true,
			Cuenta:      c.CuentaMail,
			UltimoError: c.UltimoErr,
			ConexionID:  c.ID,
		})
	}
	return out, nil
}

// EstadoDeApp es una fila de la lista de apps.
type EstadoDeApp struct {
	// ConexionID es la fila concreta; la pantalla la manda para desconectar
	// una cuenta sin arrastrar las demas
	ConexionID  string
	App         App
	Conectada   bool
	Configurada bool
	Cuenta      string
	UltimoError string
}

func (s *ServicioApps) credsDe(slug string) *Credenciales {
	if s.Creds == nil {
		return nil
	}
	c, ok := s.Creds.CredencialesDe(slug)
	if !ok || c.ClienteID == "" {
		return nil
	}
	return &c
}

// AutorizarURL crea el state y devuelve a donde mandar al dueño.
//
// el state se guarda ANTES de devolver la url: cuando el proveedor vuelva, el
// callback solo tiene el state, y sin fila no hay forma de saber de quien es.
func (s *ServicioApps) AutorizarURL(ctx context.Context, ownerID, slug string) (string, error) {
	app, ok := AppPorSlug(slug)
	if !ok {
		return "", fmt.Errorf("no existe la app %q", slug)
	}

	creds := s.credsDe(app.Slug)
	if creds == nil {
		return "", fmt.Errorf("%w: %s", ErrAppSinConfigurar, app.Slug)
	}

	state, err := NuevoState()
	if err != nil {
		return "", fmt.Errorf("no pude generar el state: %w", err)
	}
	verificador, err := NuevoVerificadorPKCE()
	if err != nil {
		return "", fmt.Errorf("no pude generar el verificador pkce: %w", err)
	}

	if err := s.Almacen.CrearEstado(ctx, modelos.EstadoOAuth{
		State:       state,
		OwnerID:     ownerID,
		Slug:        app.Slug,
		RedirectURI: s.CallbackURL,
		Verificador: verificador,
		ExpiraEn:    s.ahora().Add(VidaDelState),
	}); err != nil {
		return "", err
	}

	if app.Transporte == TransporteDirecto {
		return s.urlDirecta(app, creds, state, verificador), nil
	}

	// ruta mcp: los endpoints oauth los publica el servidor, no el catalogo.
	// se piden al `.well-known` y se guardan; si el descubrimiento falla, se
	// usa lo que ya estuviera guardado de una vez anterior
	meta, err := s.metadataDe(ctx, app)
	if err != nil {
		return "", err
	}
	app.Autorizar = meta.AuthorizationEndpoint
	app.Token = meta.TokenEndpoint
	if len(app.Scopes) == 0 {
		app.Scopes = meta.ScopesSupported
	}
	return s.urlDirecta(app, creds, state, verificador), nil
}

// metadataDe descubre (y guarda) los endpoints oauth de un servidor mcp.
//
// se intenta el descubrimiento primero porque el proveedor puede haber
// cambiado; solo si falla se recurre a lo guardado.
func (s *ServicioApps) metadataDe(ctx context.Context, app App) (modelos.MetadataOAuth, error) {
	mcp := s.MCP
	if mcp == nil {
		mcp = &ClienteMCP{PermitirEndpointPrivado: s.PermitirEndpointPrivado}
	}

	meta, err := mcp.DescubrirOAuth(ctx, app.Endpoint)
	if err == nil {
		if errGuardar := s.Almacen.GuardarMetadataOAuth(ctx, app.Endpoint, meta); errGuardar != nil {
			// no es fatal: la metadata se acaba de usar y volvera a descubrirse
			AvisarEndpointRechazado(app.Endpoint, errGuardar)
		}
		return meta, nil
	}

	guardada, errGuardada := s.Almacen.MetadataOAuthDe(ctx, app.Endpoint)
	if errGuardada != nil {
		return modelos.MetadataOAuth{}, fmt.Errorf(
			"no pude descubrir los endpoints oauth de %s: %w", app.Nombre, err)
	}
	return guardada, nil
}

// urlDirecta arma la url de autorizacion oauth 2.0.
//
// `access_type=offline` y `prompt=consent` son obligatorios en google: sin los
// dos, la segunda conexion no devuelve refresh_token y la integracion muere a
// la hora. es el error numero uno de toda integracion con google.
func (s *ServicioApps) urlDirecta(app App, creds *Credenciales, state, verificador string) string {
	v := url.Values{
		"client_id":             {creds.ClienteID},
		"redirect_uri":          {s.CallbackURL},
		"response_type":         {"code"},
		"state":                 {state},
		"code_challenge":        {DesafioPKCE(verificador)},
		"code_challenge_method": {"S256"},
	}
	if len(app.Scopes) > 0 {
		v.Set("scope", strings.Join(app.Scopes, " "))
	}
	if strings.Contains(app.Autorizar, "accounts.google.com") {
		v.Set("access_type", "offline")
		v.Set("prompt", "consent")
	}
	return app.Autorizar + "?" + v.Encode()
}

// Callback canjea el codigo y guarda la conexion cifrada.
//
// el orden importa: primero se gasta el state (atomico, un solo uso) y solo
// despues se canjea. canjear antes de gastarlo dejaria pasar un segundo
// callback con el mismo state.
func (s *ServicioApps) Callback(ctx context.Context, code, state string) (modelos.Conexion, error) {
	if strings.TrimSpace(code) == "" {
		return modelos.Conexion{}, errors.New("el callback no trae code")
	}
	if !s.Boveda.Configurada() {
		return modelos.Conexion{}, ErrBovedaSinClave
	}

	estado, err := s.Almacen.ConsumirEstado(ctx, state)
	if err != nil {
		return modelos.Conexion{}, err
	}

	app, ok := AppPorSlug(estado.Slug)
	if !ok {
		return modelos.Conexion{}, fmt.Errorf("el state apunta a una app que ya no existe: %q", estado.Slug)
	}
	creds := s.credsDe(app.Slug)
	if creds == nil {
		return modelos.Conexion{}, fmt.Errorf("%w: %s", ErrAppSinConfigurar, app.Slug)
	}

	// una app mcp no trae el endpoint de canje en el catalogo: lo publica el
	// proveedor. sin esto el canje sale a "" y revienta
	if app.Transporte == TransporteMCP && app.Token == "" {
		meta, err := s.metadataDe(ctx, app)
		if err != nil {
			return modelos.Conexion{}, err
		}
		app.Autorizar = meta.AuthorizationEndpoint
		app.Token = meta.TokenEndpoint
	}

	tokens, err := s.canjear(ctx, app, creds, code, estado.Verificador, estado.RedirectURI)
	if err != nil {
		return modelos.Conexion{}, err
	}

	conexion, err := s.guardarTokens(ctx, estado.OwnerID, app, tokens, "", "")
	if err != nil {
		return modelos.Conexion{}, err
	}

	// recien conectada: se descubren sus herramientas de una vez. el agente no
	// puede llamar lo que no sabe que existe
	if app.Transporte == TransporteMCP {
		s.descubrir(ctx, app, tokens.AccessToken)
	}
	return conexion, nil
}

// descubrir lista las herramientas del servidor y las guarda.
//
// no devuelve error: la conexion ya esta hecha y es lo que el dueño pidio. un
// descubrimiento fallido deja la app conectada pero sin herramientas, que se
// arregla en la siguiente reconexion o en el siguiente turno.
func (s *ServicioApps) descubrir(ctx context.Context, app App, token string) {
	if s.Herramientas == nil {
		return
	}
	hs, err := s.Herramientas(ctx, app.Endpoint, token)
	if err != nil {
		AvisarEndpointRechazado(app.Endpoint, err)
		return
	}
	if err := s.Almacen.GuardarHerramientas(ctx, app.Endpoint, hs); err != nil {
		AvisarEndpointRechazado(app.Endpoint, err)
	}
}

// canjear pide los tokens al proveedor.
func (s *ServicioApps) canjear(ctx context.Context, app App, creds *Credenciales, code, verificador, redirectURI string) (Tokens, error) {
	// el endpoint de canje tambien pasa por el filtro ssrf: si el catalogo se
	// manipula, esto es lo que lo para
	if !s.PermitirEndpointPrivado {
		if _, err := URLPublicaValida(ctx, app.Token); err != nil {
			AvisarEndpointRechazado(app.Token, err)
			return Tokens{}, err
		}
	}

	v := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"client_id":     {creds.ClienteID},
		"client_secret": {creds.ClienteSecreto},
		"redirect_uri":  {redirectURI},
		"code_verifier": {verificador},
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, app.Token,
		strings.NewReader(v.Encode()))
	if err != nil {
		return Tokens{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")

	resp, err := s.http().Do(req)
	if err != nil {
		return Tokens{}, fmt.Errorf("no pude canjear el codigo: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	cuerpo, err := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if err != nil {
		return Tokens{}, err
	}
	if resp.StatusCode != http.StatusOK {
		return Tokens{}, fmt.Errorf("el proveedor devolvio %d: %s",
			resp.StatusCode, recortar(string(cuerpo), 300))
	}

	return parsearTokens(cuerpo, s.ahora())
}

// parsearTokens acepta la respuesta de oauth 2.0.
func parsearTokens(cuerpo []byte, ahora time.Time) (Tokens, error) {
	var crudo struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		TokenType    string `json:"token_type"`
		Scope        string `json:"scope"`
		ExpiresIn    int    `json:"expires_in"`
	}
	if err := json.Unmarshal(cuerpo, &crudo); err != nil {
		return Tokens{}, fmt.Errorf("el proveedor no devolvio json: %w", err)
	}
	if crudo.AccessToken == "" {
		return Tokens{}, errors.New("el proveedor no devolvio access_token")
	}

	t := Tokens{
		AccessToken:  crudo.AccessToken,
		RefreshToken: crudo.RefreshToken,
		TokenType:    crudo.TokenType,
	}
	if crudo.Scope != "" {
		t.Scopes = strings.Fields(crudo.Scope)
	}
	if crudo.ExpiresIn > 0 {
		t.ExpiraEn = ahora.Add(time.Duration(crudo.ExpiresIn) * time.Second)
	}
	return t, nil
}

// guardarTokens cifra y guarda.
func (s *ServicioApps) guardarTokens(ctx context.Context, ownerID string, app App, tokens Tokens, cuentaID, cuentaMail string) (modelos.Conexion, error) {
	claro, err := json.Marshal(tokens)
	if err != nil {
		return modelos.Conexion{}, err
	}
	blob, err := s.Boveda.Sellar(claro)
	if err != nil {
		return modelos.Conexion{}, fmt.Errorf("no pude cifrar los tokens: %w", err)
	}

	etiqueta := fmt.Sprintf("%s:%s", app.Slug, ownerID)
	bovedaID, err := s.Almacen.GuardarEnBoveda(ctx, ownerID, etiqueta, blob)
	if err != nil {
		return modelos.Conexion{}, err
	}

	proveedor := modelos.ConexionMCP
	if app.Transporte == TransporteDirecto {
		proveedor = modelos.ConexionDirecto
	}

	return s.Almacen.GuardarConexion(ctx, modelos.Conexion{
		OwnerID:    ownerID,
		Slug:       app.Slug,
		CuentaID:   cuentaID,
		CuentaMail: cuentaMail,
		Proveedor:  proveedor,
		BovedaID:   &bovedaID,
		Scopes:     tokens.Scopes,
	})
}

// TokensDe lee y descifra los tokens de una conexion.
//
// es lo que usa el paso siguiente para llamar al servidor mcp: aqui se abre el
// blob y se comprueba si hay que renovar.
func (s *ServicioApps) TokensDe(ctx context.Context, c modelos.Conexion) (Tokens, error) {
	if c.BovedaID == nil {
		return Tokens{}, errors.New("la conexion no tiene tokens guardados")
	}
	blob, err := s.Almacen.LeerBoveda(ctx, *c.BovedaID)
	if err != nil {
		return Tokens{}, err
	}
	claro, err := s.Boveda.Abrir(blob)
	if err != nil {
		return Tokens{}, err
	}

	var t Tokens
	if err := json.Unmarshal(claro, &t); err != nil {
		return Tokens{}, fmt.Errorf("los tokens guardados no son json: %w", err)
	}
	return t, nil
}

// Revocar marca la conexion y borra el blob.
//
// se borra el blob DESPUES de marcar: si se borra primero y el update falla,
// queda una conexion viva sin tokens, que es un 401 sin explicacion.
func (s *ServicioApps) Revocar(ctx context.Context, ownerID, slug string) error {
	bovedaID, err := s.Almacen.RevocarConexion(ctx, ownerID, slug)
	if err != nil {
		// revocar una app que ya no tiene cuenta es el estado que se pedia
		if errors.Is(err, repositorios.ErrSinConexion) {
			return nil
		}
		return err
	}
	if bovedaID == "" {
		return nil
	}
	if err := s.Almacen.BorrarBoveda(ctx, bovedaID); err != nil {
		return fmt.Errorf("la conexion se revoco pero no pude borrar sus tokens: %w", err)
	}
	return nil
}

// renovar cambia el refresh_token por un access_token nuevo.
//
// sin esto la integracion dura una hora: google caduca el access token y el
// dueño no entiende por que "dejo de funcionar".
func (s *ServicioApps) renovar(ctx context.Context, app App, conexion modelos.Conexion, viejos Tokens) (Tokens, error) {
	if viejos.RefreshToken == "" {
		return Tokens{}, errors.New("el proveedor no dio refresh_token: hay que reconectar")
	}

	creds := s.credsDe(app.Slug)
	if creds == nil {
		return Tokens{}, fmt.Errorf("%w: %s", ErrAppSinConfigurar, app.Slug)
	}

	// los endpoints de una app mcp se descubren; los de una directa estan en
	// el catalogo
	autorizar, tokenURL := app.Autorizar, app.Token
	if app.Transporte == TransporteMCP && autorizar == "" {
		meta, err := s.metadataDe(ctx, app)
		if err != nil {
			return Tokens{}, err
		}
		autorizar, tokenURL = meta.AuthorizationEndpoint, meta.TokenEndpoint
	}
	_ = autorizar

	if !s.PermitirEndpointPrivado {
		if _, err := URLPublicaValida(ctx, tokenURL); err != nil {
			AvisarEndpointRechazado(tokenURL, err)
			return Tokens{}, err
		}
	}

	v := url.Values{
		"grant_type":    {"refresh_token"},
		"refresh_token": {viejos.RefreshToken},
		"client_id":     {creds.ClienteID},
		"client_secret": {creds.ClienteSecreto},
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, tokenURL,
		strings.NewReader(v.Encode()))
	if err != nil {
		return Tokens{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")

	resp, err := s.http().Do(req)
	if err != nil {
		return Tokens{}, fmt.Errorf("no pude renovar el token: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	cuerpo, err := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if err != nil {
		return Tokens{}, err
	}
	if resp.StatusCode != http.StatusOK {
		return Tokens{}, fmt.Errorf("el proveedor devolvio %d al renovar: %s",
			resp.StatusCode, recortar(string(cuerpo), 300))
	}

	nuevos, err := parsearTokens(cuerpo, s.ahora())
	if err != nil {
		return Tokens{}, err
	}
	// google NO devuelve refresh_token al renovar y el viejo sigue valiendo:
	// perderlo aqui dejaria la integracion muerta a la hora siguiente
	if nuevos.RefreshToken == "" {
		nuevos.RefreshToken = viejos.RefreshToken
	}
	if len(nuevos.Scopes) == 0 {
		nuevos.Scopes = viejos.Scopes
	}

	if conexion.BovedaID == nil {
		return Tokens{}, errors.New("la conexion no tiene donde guardar el token nuevo")
	}
	claro, err := json.Marshal(nuevos)
	if err != nil {
		return Tokens{}, err
	}
	blob, err := s.Boveda.Sellar(claro)
	if err != nil {
		return Tokens{}, err
	}
	if err := s.Almacen.ActualizarBoveda(ctx, *conexion.BovedaID, blob); err != nil {
		return Tokens{}, err
	}
	return nuevos, nil
}
