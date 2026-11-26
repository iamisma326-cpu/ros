package servicios

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"ros/backend/interno/modelos"
	"ros/backend/interno/repositorios"
)

var ErrAppSinConfigurar = errors.New("esa app no tiene credenciales configuradas")

type Credenciales struct {
	ClienteID      string
	ClienteSecreto string
}

type ProveedorDeCredenciales interface {
	CredencialesDe(slug string) (Credenciales, bool)
}

type Tokens struct {
	AccessToken  string    `json:"access_token"`
	RefreshToken string    `json:"refresh_token,omitempty"`
	TokenType    string    `json:"token_type,omitempty"`
	Scopes       []string  `json:"scope,omitempty"`
	ExpiraEn     time.Time `json:"expira_en,omitempty"`
}

func (t Tokens) Vencido(ahora time.Time) bool {
	if t.ExpiraEn.IsZero() {
		return false
	}
	return ahora.Add(time.Minute).After(t.ExpiraEn)
}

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

type ServicioApps struct {
	Almacen                 AlmacenApps
	Boveda                  *Boveda
	Creds                   ProveedorDeCredenciales
	CallbackURL             string
	HTTP                    *http.Client
	Ahora                   func() time.Time
	MCP                     *ClienteMCP
	Herramientas            func(ctx context.Context, endpoint, token string) ([]modelos.HerramientaDescubierta, error)
	PermitirEndpointPrivado bool
	ComposioBase            string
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
	return &http.Client{Timeout: 20 * time.Second}
}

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
		e.Configurada = s.apConfigurada(ctx, a)
		out = append(out, e)
	}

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

type EstadoDeApp struct {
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

// apConfigurada dice si la Conectar de la app puede funcionar: con credenciales
// fijas del entorno, o con el cliente que Rous ya registró ante su servidor MCP.
func (s *ServicioApps) apConfigurada(ctx context.Context, app App) bool {
	if s.credsDe(app.Slug) != nil {
		return true
	}
	if app.Transporte != TransporteMCP {
		return false
	}
	meta, err := s.Almacen.MetadataOAuthDe(ctx, app.Endpoint)
	return err == nil && meta.ClientID != ""
}

// credencialesDeApp prefiere las credenciales fijas del entorno (GOOGLE_CLIENT_ID
// y compañía) y si no hay, usa el cliente que Rous registró ante el servidor
// MCP (Notion, Linear): el registro queda guardado en los metadatos OAuth.
func (s *ServicioApps) credencialesDeApp(ctx context.Context, app App) *Credenciales {
	if c := s.credsDe(app.Slug); c != nil {
		return c
	}
	if app.Transporte != TransporteMCP {
		return nil
	}
	meta, err := s.Almacen.MetadataOAuthDe(ctx, app.Endpoint)
	if err != nil || meta.ClientID == "" {
		return nil
	}
	return &Credenciales{ClienteID: meta.ClientID, ClienteSecreto: meta.ClientSecret}
}

func (s *ServicioApps) AutorizarURL(ctx context.Context, ownerID, slug string) (string, error) {
	app, ok := AppPorSlug(slug)
	if !ok {
		return "", fmt.Errorf("no existe la app %q", slug)
	}

	if app.Transporte == TransporteDirecto {
		creds := s.credencialesDeApp(ctx, app)
		if creds == nil {
			return "", fmt.Errorf("%w: %s", ErrAppSinConfigurar, app.Slug)
		}
		state, verificador, err := s.nuevoEstado(ctx, ownerID, app.Slug)
		if err != nil {
			return "", err
		}
		return s.urlDirecta(app, creds, state, verificador), nil
	}

	// MCP: los endpoints y el cliente registrado salen de los metadatos; el
	// registro es lo que crea las credenciales en la primera Conectar.
	meta, err := s.metadataDe(ctx, app)
	if err != nil {
		return "", err
	}
	creds := s.credencialesDeApp(ctx, app)
	if creds == nil {
		if meta.ClientID == "" {
			return "", fmt.Errorf("%w: %s", ErrAppSinConfigurar, app.Slug)
		}
		creds = &Credenciales{ClienteID: meta.ClientID, ClienteSecreto: meta.ClientSecret}
	}

	state, verificador, err := s.nuevoEstado(ctx, ownerID, app.Slug)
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

func (s *ServicioApps) nuevoEstado(ctx context.Context, ownerID, slug string) (string, string, error) {
	state, err := NuevoState()
	if err != nil {
		return "", "", fmt.Errorf("no pude generar el state: %w", err)
	}
	verificador, err := NuevoVerificadorPKCE()
	if err != nil {
		return "", "", fmt.Errorf("no pude generar el verificador pkce: %w", err)
	}
	if err := s.Almacen.CrearEstado(ctx, modelos.EstadoOAuth{
		State:       state,
		OwnerID:     ownerID,
		Slug:        slug,
		RedirectURI: s.CallbackURL,
		Verificador: verificador,
		ExpiraEn:    s.ahora().Add(VidaDelState),
	}); err != nil {
		return "", "", err
	}
	return state, verificador, nil
}

func (s *ServicioApps) metadataDe(ctx context.Context, app App) (modelos.MetadataOAuth, error) {
	mcp := s.MCP
	if mcp == nil {
		mcp = &ClienteMCP{PermitirEndpointPrivado: s.PermitirEndpointPrivado}
	}

	// Lo que ya está guardado manda. El cliente que se registró ante el
	// servidor MCP es el dueño de los tokens ya emitidos: si se registra uno
	// nuevo, el refresh_token deja de valer en esa casa ("client id mismatch")
	// y la conexión se queda muerta sin aviso. Por eso, si hay un cliente
	// guardado, no se vuelve a registrar: solo se refrescan los endpoints.
	guardada, errGuardada := s.Almacen.MetadataOAuthDe(ctx, app.Endpoint)
	if errGuardada == nil && guardada.ClientID != "" {
		meta, err := mcp.DescubrirOAuth(ctx, app.Endpoint)
		if err != nil {
			return guardada, nil
		}
		meta.ClientID, meta.ClientSecret = guardada.ClientID, guardada.ClientSecret
		if errGuardar := s.Almacen.GuardarMetadataOAuth(ctx, app.Endpoint, meta); errGuardar != nil {
			AvisarEndpointRechazado(app.Endpoint, errGuardar)
		}
		return meta, nil
	}

	meta, err := mcp.DescubrirOAuth(ctx, app.Endpoint)
	if err == nil {
		// Si el servidor lo permite, Rous se registra como cliente y deja el
		// client_id guardado: así Notion y Linear no piden credenciales a mano.
		if meta.ClientID == "" && meta.RegistrationEndpoint != "" {
			if id, secreto, errReg := mcp.RegistrarCliente(ctx, meta.RegistrationEndpoint, s.CallbackURL); errReg == nil {
				meta.ClientID, meta.ClientSecret = id, secreto
				slog.Info("cliente oauth registrado", "app", app.Slug, "registro", meta.RegistrationEndpoint)
			} else {
				AvisarEndpointRechazado(meta.RegistrationEndpoint, errReg)
			}
		}
		if errGuardar := s.Almacen.GuardarMetadataOAuth(ctx, app.Endpoint, meta); errGuardar != nil {
			AvisarEndpointRechazado(app.Endpoint, errGuardar)
		}
		return meta, nil
	}

	if errGuardada == nil {
		return guardada, nil
	}
	return modelos.MetadataOAuth{}, fmt.Errorf(
		"no pude descubrir los endpoints oauth de %s: %w", app.Nombre, err)
}

func (s *ServicioApps) urlDirecta(app App, creds *Credenciales, state, verificador string) string {
	v := url.Values{
		"client_id":             {creds.ClienteID},
		"redirect_uri":          {s.CallbackURL},
		"response_type":         {"code"},
		"state":                 {state},
		"code_challenge":        {DesafioPKCE(verificador)},
		"code_challenge_method": {"S256"},
	}
	if app.Transporte == TransporteMCP {
		// La especificación de MCP (RFC 8707) exige pedir el token ligado al
		// recurso concreto; Notion lo rechaza sin este parámetro.
		v.Set("resource", app.Endpoint)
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
	creds := s.credencialesDeApp(ctx, app)
	if creds == nil {
		return modelos.Conexion{}, fmt.Errorf("%w: %s", ErrAppSinConfigurar, app.Slug)
	}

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

	if app.Transporte == TransporteMCP {
		s.descubrir(ctx, app, tokens.AccessToken)
	}
	return conexion, nil
}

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

func (s *ServicioApps) canjear(ctx context.Context, app App, creds *Credenciales, code, verificador, redirectURI string) (Tokens, error) {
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
	if app.Transporte == TransporteMCP {
		v.Set("resource", app.Endpoint)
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

func (s *ServicioApps) Revocar(ctx context.Context, ownerID, slug string) error {
	bovedaID, err := s.Almacen.RevocarConexion(ctx, ownerID, slug)
	if err != nil {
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

func (s *ServicioApps) renovar(ctx context.Context, app App, conexion modelos.Conexion, viejos Tokens) (Tokens, error) {
	if viejos.RefreshToken == "" {
		return Tokens{}, errors.New("el proveedor no dio refresh_token: hay que reconectar")
	}

	// El servidor MCP se consulta primero: es lo que registra el cliente si
	// todavía no hay uno y lo que dice dónde está el endpoint de tokens. Sin
	// esto, una app que se conectó con cliente dinámico no renueva nunca.
	autorizar, tokenURL := app.Autorizar, app.Token
	if app.Transporte == TransporteMCP && autorizar == "" {
		meta, err := s.metadataDe(ctx, app)
		if err != nil {
			return Tokens{}, err
		}
		autorizar, tokenURL = meta.AuthorizationEndpoint, meta.TokenEndpoint
	}
	_ = autorizar

	creds := s.credencialesDeApp(ctx, app)
	if creds == nil {
		return Tokens{}, fmt.Errorf("%w: %s", ErrAppSinConfigurar, app.Slug)
	}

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
	if app.Transporte == TransporteMCP {
		v.Set("resource", app.Endpoint)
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
		detalle := recortar(string(cuerpo), 300)
		// El proveedor dice «invalid_grant» cuando el refresh token ya no
		// sirve: hay que volver a conectar la app desde cero.
		if strings.Contains(detalle, "invalid_grant") ||
			strings.Contains(detalle, "invalid_client") {
			return Tokens{}, fmt.Errorf(
				"%w: el proveedor ya no acepta el refresh token (%s): hay que volver a conectar %s",
				ErrAppSinConfigurar, detalle, app.Nombre)
		}
		return Tokens{}, fmt.Errorf("el proveedor devolvio %d al renovar: %s",
			resp.StatusCode, detalle)
	}

	nuevos, err := parsearTokens(cuerpo, s.ahora())
	if err != nil {
		return Tokens{}, err
	}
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
