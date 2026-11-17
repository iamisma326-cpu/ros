// cliente mcp: descubrimiento oauth y llamada a herramientas (§16.1 ruta A).
//
// mcp (model context protocol) es json-rpc 2.0 sobre http. la fase 7 tiene que
// hablar con el servidor remoto de verdad: listar herramientas, llamarlas y
// descubrir el endpoint oauth del proveedor por `.well-known`.
//
// lo que se implementa y lo que no: `initialize`, `tools/list` y `tools/call`,
// que es todo lo que hace falta para que el agente use una app. no se
// implementan resources ni prompts: ninguna de las 8 apps del catalogo los
// necesita para lo que pide el plan.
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

// VersionMCP es la version del protocolo que se pide en `initialize`.
const VersionMCP = "2025-06-18"

// ErrMCP es un error del servidor mcp.
var ErrMCP = errors.New("el servidor mcp no respondio bien")

// ClienteMCP habla con un servidor mcp remoto.
type ClienteMCP struct {
	HTTP *http.Client
	// Ahora permite fijar el reloj en pruebas
	Ahora func() time.Time
	// PermitirEndpointPrivado salta el filtro ssrf. SOLO pruebas
	PermitirEndpointPrivado bool
}

func (c *ClienteMCP) http() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{Timeout: 30 * time.Second}
}

// peticionJSONRPC es el sobre de json-rpc 2.0.
type peticionJSONRPC struct {
	JSONRPC string `json:"jsonrpc"`
	ID      int64  `json:"id,omitempty"`
	Method  string `json:"method"`
	Params  any    `json:"params,omitempty"`
}

// respuestaJSONRPC es el sobre de vuelta.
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

// contador da ids unicos sin compartir estado mutable delicado.
var contador int64

// AutenticacionMCP dice como viaja el token de un servidor mcp.
//
// `oauth` y `bearer` lo mandan en `Authorization: Bearer`; `x-api-key` en
// `X-Api-Key`. la diferencia es solo la cabecera, pero un servidor que espera
// una y recibe la otra contesta 401 y parece que el token esta mal.
const (
	AuthOAuth   = "oauth"
	AuthBearer  = "bearer"
	AuthAPIKey  = "x-api-key"
	// AuthNinguna es un servidor publico: hay mcps abiertos (documentacion,
	// busqueda) que no piden nada, y exigirles un token inventado no tiene
	// sentido
	AuthNinguna = "ninguna"
)

// AuthValida comprueba que la forma de autenticar existe.
func AuthValida(auth string) bool {
	switch auth {
	case AuthOAuth, AuthBearer, AuthAPIKey, AuthNinguna:
		return true
	}
	return false
}

// ponToken escribe la cabecera que toca. centralizado para que no haya dos
// formas distintas de autenticar en el mismo cliente.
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

// llamar hace una peticion json-rpc.
//
// la comprobacion ssrf se hace ANTES de cada salto, no solo al conectar.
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

	// mcp puede responder por sse: `data: {...}`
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

// extraerDelStream saca el primer `data:` de una respuesta sse.
func extraerDelStream(crudo []byte) []byte {
	for _, linea := range strings.Split(string(crudo), "\n") {
		if resto, ok := strings.CutPrefix(strings.TrimSpace(linea), "data:"); ok {
			return []byte(strings.TrimSpace(resto))
		}
	}
	return crudo
}

// Iniciar manda `initialize`. devuelve los scopes que el servidor pide, que
// es lo que hay que meter en la url de autorizacion.
func (c *ClienteMCP) Iniciar(ctx context.Context, endpoint, token string) ([]string, error) {
	return c.IniciarCon(ctx, endpoint, token, AuthOAuth)
}

// IniciarCon es Iniciar con la autenticacion explicita.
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
		// algunos servidores ponen los scopes en _meta
		Meta struct {
			AuthScopes []string `json:"authScopes"`
		} `json:"_meta"`
	}
	if err := json.Unmarshal(res, &init); err != nil {
		// initialize vacio no es fatal: se puede seguir con tools/list
		slog.Debug("initialize sin cuerpo util", "error", err)
		return nil, nil
	}
	if len(init.AuthScopes) > 0 {
		return init.AuthScopes, nil
	}
	return init.Meta.AuthScopes, nil
}

// Herramientas lista lo que expone el servidor.
//
// se guarda el esquema tal cual: el agente necesita los parametros para
// rellenarlos, y descubrirlos otra vez en cada turno es gastar tokens.
func (c *ClienteMCP) Herramientas(ctx context.Context, endpoint, token string) ([]modelos.HerramientaDescubierta, error) {
	return c.HerramientasCon(ctx, endpoint, token, AuthOAuth)
}

// HerramientasCon es Herramientas con la autenticacion explicita.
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
			// un esquema vacio no es valido para el agente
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

// Llamar ejecuta una herramienta y devuelve el texto del resultado.
func (c *ClienteMCP) Llamar(ctx context.Context, endpoint, token, nombre string, argumentos map[string]any) (string, error) {
	return c.LlamarCon(ctx, endpoint, token, AuthOAuth, nombre, argumentos)
}

// LlamarCon es Llamar con la autenticacion explicita.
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
		return texto, fmt.Errorf("%w: la herramienta %q fallo: %s", ErrMCP, nombre, recortar(texto, 300))
	}
	if texto == "" {
		return "la herramienta no devolvio texto", nil
	}
	return texto, nil
}

// DescubrirOAuth pregunta al servidor por su metadata oauth (RFC 8414).
//
// es el `$0` del plan: el proveedor dice donde autorizar y donde canjear, y
// asi no hay endpoints cableados a mano en el catalogo.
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

	// (1) la ruta propia del servidor, (2) el .well-known del origen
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
