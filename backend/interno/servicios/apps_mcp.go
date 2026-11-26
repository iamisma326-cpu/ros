package servicios

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"time"

	"ros/backend/interno/modelos"
)

const VersionMCP = "2025-06-18"

var ErrMCP = errors.New("el servidor mcp no respondio bien")

// ErrHerramienta dice que el servidor MCP respondió y que lo que falló fue
// la llamada: arguments que no valen, una herramienta que no existe, un
// permiso que falta. La conexión está viva, así que no se puede marcar como
// rota: si se marcara, la interfazDiría que Notion está caído cuando lo que
// pasa es que la petición estaba mal.
var ErrHerramienta = errors.New("la herramienta no pudo hacer lo que se le pidió")

type ClienteMCP struct {
	HTTP                    *http.Client
	Ahora                   func() time.Time
	PermitirEndpointPrivado bool
}

func (c *ClienteMCP) http() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{Timeout: 30 * time.Second}
}

type peticionJSONRPC struct {
	JSONRPC string `json:"jsonrpc"`
	ID      int64  `json:"id,omitempty"`
	Method  string `json:"method"`
	Params  any    `json:"params,omitempty"`
}

type respuestaJSONRPC struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      int64           `json:"id"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *errorJSONRPC   `json:"error,omitempty"`
}

type errorJSONRPC struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

var contador int64

const (
	AuthOAuth   = "oauth"
	AuthBearer  = "bearer"
	AuthAPIKey  = "x-api-key"
	AuthNinguna = "ninguna"
)

func AuthValida(auth string) bool {
	switch auth {
	case AuthOAuth, AuthBearer, AuthAPIKey, AuthNinguna:
		return true
	}
	return false
}

func ponToken(req *http.Request, token, auth string) {
	if token == "" {
		return
	}
	if auth == AuthAPIKey {
		req.Header.Set("X-Api-Key", token)
		return
	}
	req.Header.Set("Authorization", "Bearer "+token)
}

func (c *ClienteMCP) llamar(ctx context.Context, endpoint, token, auth, metodo string, params any) (json.RawMessage, error) {
	if !c.PermitirEndpointPrivado {
		if _, err := URLPublicaValida(ctx, endpoint); err != nil {
			AvisarEndpointRechazado(endpoint, err)
			return nil, err
		}
	}

	id := atomic.AddInt64(&contador, 1)
	cuerpo, err := json.Marshal(peticionJSONRPC{
		JSONRPC: "2.0", ID: id, Method: metodo, Params: params,
	})
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(cuerpo))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	ponToken(req, token, auth)

	resp, err := c.http().Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrMCP, err)
	}
	defer func() { _ = resp.Body.Close() }()

	crudo, err := io.ReadAll(io.LimitReader(resp.Body, 2*1024*1024))
	if err != nil {
		return nil, err
	}

	if strings.HasPrefix(resp.Header.Get("Content-Type"), "text/event-stream") {
		crudo = extraerDelStream(crudo)
	}

	if resp.StatusCode == http.StatusUnauthorized {
		return nil, fmt.Errorf("%w: el token no vale (401)", ErrMCP)
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("%w: http %d: %s", ErrMCP, resp.StatusCode, recortar(string(crudo), 300))
	}

	var r respuestaJSONRPC
	if err := json.Unmarshal(crudo, &r); err != nil {
		return nil, fmt.Errorf("%w: no es json: %s", ErrMCP, recortar(string(crudo), 200))
	}
	if r.Error != nil {
		return nil, fmt.Errorf("%w: %s", ErrMCP, r.Error.Message)
	}
	return r.Result, nil
}

func extraerDelStream(crudo []byte) []byte {
	for _, linea := range strings.Split(string(crudo), "\n") {
		if resto, ok := strings.CutPrefix(strings.TrimSpace(linea), "data:"); ok {
			return []byte(strings.TrimSpace(resto))
		}
	}
	return crudo
}

func (c *ClienteMCP) Iniciar(ctx context.Context, endpoint, token string) ([]string, error) {
	return c.IniciarCon(ctx, endpoint, token, AuthOAuth)
}

func (c *ClienteMCP) IniciarCon(ctx context.Context, endpoint, token, auth string) ([]string, error) {
	res, err := c.llamar(ctx, endpoint, token, auth, "initialize", map[string]any{
		"protocolVersion": VersionMCP,
		"capabilities":    map[string]any{},
		"clientInfo": map[string]any{
			"name":    "ros",
			"version": "1.0.0",
		},
	})
	if err != nil {
		return nil, err
	}

	var init struct {
		Capabilities map[string]any `json:"capabilities"`
		AuthScopes   []string       `json:"authScopes"`
		Meta         struct {
			AuthScopes []string `json:"authScopes"`
		} `json:"_meta"`
	}
	if err := json.Unmarshal(res, &init); err != nil {
		slog.Debug("initialize sin cuerpo util", "error", err)
		return nil, nil
	}
	if len(init.AuthScopes) > 0 {
		return init.AuthScopes, nil
	}
	return init.Meta.AuthScopes, nil
}

func (c *ClienteMCP) Herramientas(ctx context.Context, endpoint, token string) ([]modelos.HerramientaDescubierta, error) {
	return c.HerramientasCon(ctx, endpoint, token, AuthOAuth)
}

func (c *ClienteMCP) HerramientasCon(ctx context.Context, endpoint, token, auth string) ([]modelos.HerramientaDescubierta, error) {
	res, err := c.llamar(ctx, endpoint, token, auth, "tools/list", map[string]any{})
	if err != nil {
		return nil, err
	}

	var lista struct {
		Herramientas []struct {
			Nombre      string          `json:"name"`
			Descripcion string          `json:"description"`
			Esquema     json.RawMessage `json:"inputSchema"`
		} `json:"tools"`
	}
	if err := json.Unmarshal(res, &lista); err != nil {
		return nil, fmt.Errorf("%w: tools/list no devolvio la forma esperada: %v", ErrMCP, err)
	}

	out := make([]modelos.HerramientaDescubierta, 0, len(lista.Herramientas))
	for _, h := range lista.Herramientas {
		if h.Nombre == "" {
			continue
		}
		esquema := h.Esquema
		if len(esquema) == 0 {
			esquema = json.RawMessage(`{"type":"object","properties":{}}`)
		}
		out = append(out, modelos.HerramientaDescubierta{
			RedirectURI: endpoint,
			Nombre:      h.Nombre,
			Descripcion: h.Descripcion,
			Esquema:     esquema,
		})
	}
	return out, nil
}

func (c *ClienteMCP) Llamar(ctx context.Context, endpoint, token, nombre string, argumentos map[string]any) (string, error) {
	return c.LlamarCon(ctx, endpoint, token, AuthOAuth, nombre, argumentos)
}

func (c *ClienteMCP) LlamarCon(ctx context.Context, endpoint, token, auth, nombre string, argumentos map[string]any) (string, error) {
	if argumentos == nil {
		argumentos = map[string]any{}
	}

	res, err := c.llamar(ctx, endpoint, token, auth, "tools/call", map[string]any{
		"name":      nombre,
		"arguments": argumentos,
	})
	if err != nil {
		return "", err
	}

	var salida struct {
		Contenido []struct {
			Tipo  string `json:"type"`
			Texto string `json:"text"`
		} `json:"content"`
		EsError bool `json:"isError"`
	}
	if err := json.Unmarshal(res, &salida); err != nil {
		return "", fmt.Errorf("%w: tools/call no devolvio la forma esperada: %v", ErrMCP, err)
	}

	var partes []string
	for _, c := range salida.Contenido {
		if c.Tipo == "text" && c.Texto != "" {
			partes = append(partes, c.Texto)
		}
	}
	texto := strings.Join(partes, "\n\n")
	if salida.EsError {
		return texto, fmt.Errorf("%w: %w: la herramienta %q fallo: %s", ErrMCP, ErrHerramienta, nombre, recortar(texto, 300))
	}
	if texto == "" {
		return "la herramienta no devolvio texto", nil
	}
	return texto, nil
}

func (c *ClienteMCP) DescubrirOAuth(ctx context.Context, endpoint string) (modelos.MetadataOAuth, error) {
	if !c.PermitirEndpointPrivado {
		if _, err := URLPublicaValida(ctx, endpoint); err != nil {
			return modelos.MetadataOAuth{}, err
		}
	}

	u, err := url.Parse(endpoint)
	if err != nil {
		return modelos.MetadataOAuth{}, err
	}

	candidatas := []string{
		strings.TrimSuffix(endpoint, "/") + "/.well-known/oauth-authorization-server",
		u.Scheme + "://" + u.Host + "/.well-known/oauth-authorization-server",
		u.Scheme + "://" + u.Host + "/.well-known/openid-configuration",
	}

	for _, destino := range candidatas {
		meta, err := c.pedirMetadata(ctx, destino)
		if err == nil {
			return meta, nil
		}
	}
	return modelos.MetadataOAuth{}, fmt.Errorf("%w: ningun .well-known de %s respondio", ErrMCP, u.Host)
}

// RegistrarCliente se inscribe como cliente OAuth público en el servidor MCP
// (dynamic client registration). Devuelve el client_id que hay que usar en la
// autorización; el secreto puede venir vacío porque el cliente es público y
// la protección es el PKCE.
func (c *ClienteMCP) RegistrarCliente(ctx context.Context, registro, callbackURL string) (string, string, error) {
	if !c.PermitirEndpointPrivado {
		if _, err := URLPublicaValida(ctx, registro); err != nil {
			AvisarEndpointRechazado(registro, err)
			return "", "", err
		}
	}
	if callbackURL == "" {
		return "", "", errors.New("sin callback url no hay registro que hacer")
	}

	cuerpo, err := json.Marshal(map[string]any{
		"client_name":                "Rous ✨",
		"redirect_uris":              []string{callbackURL},
		"grant_types":                []string{"authorization_code", "refresh_token"},
		"response_types":             []string{"code"},
		"token_endpoint_auth_method": "none",
	})
	if err != nil {
		return "", "", err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, registro, bytes.NewReader(cuerpo))
	if err != nil {
		return "", "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := c.http().Do(req)
	if err != nil {
		return "", "", fmt.Errorf("%w: no pude registrar el cliente: %v", ErrMCP, err)
	}
	defer func() { _ = resp.Body.Close() }()

	datos, err := io.ReadAll(io.LimitReader(resp.Body, 32*1024))
	if err != nil {
		return "", "", err
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return "", "", fmt.Errorf("%w: el registro contestó %d: %s",
			ErrMCP, resp.StatusCode, recortar(string(datos), 200))
	}

	var salida struct {
		ClientID     string `json:"client_id"`
		ClientSecret string `json:"client_secret"`
	}
	if err := json.Unmarshal(datos, &salida); err != nil {
		return "", "", fmt.Errorf("%w: el registro no devolvió json: %s", ErrMCP, recortar(string(datos), 200))
	}
	if salida.ClientID == "" {
		return "", "", fmt.Errorf("%w: el registro no devolvió client_id", ErrMCP)
	}
	return salida.ClientID, salida.ClientSecret, nil
}

func (c *ClienteMCP) pedirMetadata(ctx context.Context, destino string) (modelos.MetadataOAuth, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, destino, nil)
	if err != nil {
		return modelos.MetadataOAuth{}, err
	}
	req.Header.Set("Accept", "application/json")

	resp, err := c.http().Do(req)
	if err != nil {
		return modelos.MetadataOAuth{}, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return modelos.MetadataOAuth{}, fmt.Errorf("http %d", resp.StatusCode)
	}

	cuerpo, err := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if err != nil {
		return modelos.MetadataOAuth{}, err
	}

	var meta modelos.MetadataOAuth
	if err := json.Unmarshal(cuerpo, &meta); err != nil {
		return modelos.MetadataOAuth{}, err
	}
	if meta.AuthorizationEndpoint == "" || meta.TokenEndpoint == "" {
		return modelos.MetadataOAuth{}, errors.New("metadata sin endpoints")
	}
	return meta, nil
}
