package controladores

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/go-chi/chi/v5"

	"ros/backend/interno/repositorios"
	"ros/backend/interno/servicios"
)

type ControladorApps struct {
	Apps    *servicios.ServicioApps
	OwnerID string
	WebURL  string
}

func (c *ControladorApps) dueno() string {
	if c.OwnerID != "" {
		return c.OwnerID
	}
	return "dueno"
}

func (c *ControladorApps) Rutas(r chi.Router) {
	r.Get("/api/apps", c.Listar)
	r.Get("/api/apps/{slug}/conectar", c.Conectar)
	r.Post("/api/apps/{slug}/connect", c.ConectarJSON)
	r.Post("/api/apps/{slug}/revocar", c.Revocar)
	r.Post("/api/apps/{slug}/accounts/{id}/disconnect", c.DesconectarCuenta)

	r.Post("/api/apps/mcp", c.ConectarMCP)

	r.Post("/api/apps/composio", c.ConectarComposio)
	r.Post("/api/apps/composio/enlazar", c.EnlazarComposio)

	r.Get("/api/apps/catalog", c.Listar)
	r.Post("/api/apps/setup-status", c.EstadoDeEmparejamiento)
	r.Post("/api/apps/setup-cancel", c.CancelarEmparejamiento)
	r.Post("/api/apps/setup-return", c.CancelarEmparejamiento)
	r.Get("/api/apps/{slug}/icon", SinIcono)
	r.Get("/api/apps/discovery/{id}", SinEmparejamiento)
	r.Post("/api/apps/discovery/{id}/authorize", SinEmparejamiento)
	r.Post("/api/apps/discovery/{id}/complete", SinEmparejamiento)
	r.Post("/api/apps/discovery/{id}/instance", SinEmparejamiento)
}

func (c *ControladorApps) RutasPublicas(r chi.Router) {
	r.Get("/api/apps/callback", c.Callback)
}

func RutasApagadas(r chi.Router) {
	apagado := func(w http.ResponseWriter, _ *http.Request) {
		escribirError(w, http.StatusServiceUnavailable,
			"las apps no están configuradas: falta BOVEDA_CLAVE")
	}
	r.Get("/api/apps", apagado)
	r.Get("/api/apps/{slug}/conectar", apagado)
	r.Post("/api/apps/{slug}/connect", apagado)
	r.Post("/api/apps/{slug}/revocar", apagado)
	r.Post("/api/apps/{slug}/accounts/{id}/disconnect", apagado)
	r.Get("/api/apps/catalog", func(w http.ResponseWriter, _ *http.Request) {
		escribirJSON(w, http.StatusOK, []any{})
	})
	r.Post("/api/apps/mcp", apagado)
	r.Post("/api/apps/composio", apagado)
	r.Post("/api/apps/composio/enlazar", apagado)
	r.Post("/api/apps/setup-status", func(w http.ResponseWriter, _ *http.Request) {
		escribirJSON(w, http.StatusOK, map[string]any{"completed": []any{}, "apps": []any{}})
	})
	r.Post("/api/apps/setup-cancel", func(w http.ResponseWriter, _ *http.Request) {
		escribirJSON(w, http.StatusOK, map[string]any{"ok": true})
	})
	r.Post("/api/apps/setup-return", func(w http.ResponseWriter, _ *http.Request) {
		escribirJSON(w, http.StatusOK, map[string]any{"ok": true})
	})
	r.Get("/api/apps/{slug}/icon", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
}

func RutasApagadasPublicas(r chi.Router) {
	r.Get("/api/apps/callback", func(w http.ResponseWriter, _ *http.Request) {
		escribirError(w, http.StatusServiceUnavailable,
			"las apps no están configuradas: falta BOVEDA_CLAVE")
	})
}

func (c *ControladorApps) Listar(w http.ResponseWriter, r *http.Request) {
	if c.Apps == nil {
		escribirJSON(w, http.StatusOK, []any{})
		return
	}

	lista, err := c.Apps.Listar(r.Context(), c.dueno())
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude leer las apps")
		return
	}

	out := make([]map[string]any, 0, len(lista))
	for _, e := range lista {
		out = append(out, filaDeApp(e))
	}
	escribirJSON(w, http.StatusOK, out)
}

func filaDeApp(e servicios.EstadoDeApp) map[string]any {
	estado := "not_configured"
	switch {
	case e.Conectada:
		estado = "connected"
	case e.Configurada:
		estado = "disconnected"
	}
	descripcion := "servidor mcp"
	switch {
	case e.App.Transporte == servicios.TransporteDirecto:
		descripcion = "conexión directa"
	case strings.HasPrefix(e.App.Slug, "composio-"):
		descripcion = "catálogo de composio"
	}
	fila := map[string]any{
		"slug":            e.App.Slug,
		"name":            e.App.Nombre,
		"description":     descripcion,
		"status":          estado,
		"triggersEnabled": false,
		"canReconnect":    e.App.Transporte == servicios.TransporteMCP && e.Configurada,
	}
	if e.App.Motivo != "" {
		fila["reason"] = e.App.Motivo
	}
	if e.Cuenta != "" {
		fila["accountName"] = e.Cuenta
	}
	if e.Cuenta != "" {
		fila["accountEmail"] = e.Cuenta
	}
	if e.ConexionID != "" {
		fila["connectionId"] = e.ConexionID
	}
	if e.UltimoError != "" {
		fila["error"] = e.UltimoError
	}
	return fila
}

func (c *ControladorApps) Conectar(w http.ResponseWriter, r *http.Request) {
	if c.Apps == nil {
		escribirError(w, http.StatusServiceUnavailable, "las apps no estan configuradas")
		return
	}

	slug := chi.URLParam(r, "slug")
	destino, err := c.Apps.AutorizarURL(r.Context(), c.dueno(), slug)
	if err != nil {
		escribirError(w, http.StatusBadRequest, err.Error())
		return
	}
	http.Redirect(w, r, destino, http.StatusFound)
}

func (c *ControladorApps) ConectarJSON(w http.ResponseWriter, r *http.Request) {
	if c.Apps == nil {
		escribirError(w, http.StatusServiceUnavailable, "las apps no estan configuradas")
		return
	}
	slug := chi.URLParam(r, "slug")
	destino, err := c.Apps.AutorizarURL(r.Context(), c.dueno(), slug)
	if err != nil {
		escribirError(w, http.StatusBadRequest, err.Error())
		return
	}
	escribirJSON(w, http.StatusOK, map[string]any{"url": destino})
}

func (c *ControladorApps) ConectarMCP(w http.ResponseWriter, r *http.Request) {
	if c.Apps == nil {
		escribirError(w, http.StatusServiceUnavailable, "las apps no estan configuradas")
		return
	}

	var entrada struct {
		Name     string `json:"name"`
		Endpoint string `json:"endpoint"`
		Auth     string `json:"auth"`
		Token    string `json:"token"`
	}
	cuerpo, err := io.ReadAll(io.LimitReader(r.Body, 64*1024))
	if err != nil {
		escribirError(w, http.StatusBadRequest, "no pude leer la petición")
		return
	}
	if err := json.Unmarshal(cuerpo, &entrada); err != nil {
		escribirError(w, http.StatusBadRequest, "la petición no es json válido")
		return
	}
	if entrada.Auth == "" {
		entrada.Auth = servicios.AuthBearer
	}

	conexion, err := c.Apps.ConectarMCPPropio(r.Context(), c.dueno(),
		entrada.Name, entrada.Endpoint, entrada.Auth, entrada.Token)
	if err != nil {
		estado := http.StatusBadRequest
		if errors.Is(err, servicios.ErrMCP) {
			estado = http.StatusBadGateway
		}
		escribirError(w, estado, err.Error())
		return
	}

	escribirJSON(w, http.StatusCreated, map[string]any{
		"id":       conexion.ID,
		"slug":     conexion.Slug,
		"name":     conexion.Nombre,
		"endpoint": conexion.Endpoint,
	})
}

func (c *ControladorApps) ConectarComposio(w http.ResponseWriter, r *http.Request) {
	if c.Apps == nil {
		escribirError(w, http.StatusServiceUnavailable, "las apps no estan configuradas")
		return
	}

	var entrada struct {
		APIKey  string `json:"api_key"`
		Toolkit string `json:"toolkit"`
	}
	cuerpo, err := io.ReadAll(io.LimitReader(r.Body, 16*1024))
	if err != nil {
		escribirError(w, http.StatusBadRequest, "no pude leer la petición")
		return
	}
	if err := json.Unmarshal(cuerpo, &entrada); err != nil {
		escribirError(w, http.StatusBadRequest, "la petición no es json válido")
		return
	}

	if strings.TrimSpace(entrada.Toolkit) != "" {
		conexion, err := c.Apps.ConectarComposioSinAuth(r.Context(), c.dueno(), entrada.APIKey, entrada.Toolkit)
		if err != nil {
			escribirError(w, estadoDeComposio(err), err.Error())
			return
		}
		escribirJSON(w, http.StatusCreated, map[string]any{
			"apps":  []any{conexion},
			"total": 1,
		})
		return
	}

	conexiones, err := c.Apps.ConectarComposio(r.Context(), c.dueno(), entrada.APIKey, c.volverA())
	if err != nil {
		estado := estadoDeComposio(err)
		escribirError(w, estado, err.Error())
		return
	}

	escribirJSON(w, http.StatusCreated, map[string]any{
		"apps":   conexiones,
		"total":  len(conexiones),
		"enlace": "POST /api/apps/composio/enlazar con {\"api_key\":\"…\",\"toolkit\":\"slack\"}",
	})
}

func (c *ControladorApps) EnlazarComposio(w http.ResponseWriter, r *http.Request) {
	if c.Apps == nil {
		escribirError(w, http.StatusServiceUnavailable, "las apps no estan configuradas")
		return
	}

	var entrada struct {
		APIKey string `json:"api_key"`
		App    string `json:"toolkit"`
	}
	cuerpo, err := io.ReadAll(io.LimitReader(r.Body, 16*1024))
	if err != nil {
		escribirError(w, http.StatusBadRequest, "no pude leer la petición")
		return
	}
	if err := json.Unmarshal(cuerpo, &entrada); err != nil {
		escribirError(w, http.StatusBadRequest, "la petición no es json válido")
		return
	}

	destino, err := c.Apps.EnlazarComposio(r.Context(), c.dueno(), entrada.APIKey,
		entrada.App, c.volverA())
	if err != nil {
		escribirError(w, estadoDeComposio(err), err.Error())
		return
	}
	escribirJSON(w, http.StatusOK, map[string]any{"url": destino})
}

func estadoDeComposio(err error) int {
	if errors.Is(err, servicios.ErrComposioClave) {
		return http.StatusBadRequest
	}
	if errors.Is(err, servicios.ErrComposio) {
		return http.StatusBadGateway
	}
	return http.StatusBadRequest
}

func (c *ControladorApps) volverA() string {
	if c.WebURL == "" {
		return ""
	}
	return strings.TrimRight(c.WebURL, "/") + "/apps"
}

func (c *ControladorApps) DesconectarCuenta(w http.ResponseWriter, r *http.Request) {
	if c.Apps == nil {
		escribirError(w, http.StatusServiceUnavailable, "las apps no estan configuradas")
		return
	}
	if err := c.Apps.RevocarCuenta(r.Context(), c.dueno(), chi.URLParam(r, "id")); err != nil {
		if errors.Is(err, repositorios.ErrIDNoValido) {
			escribirError(w, http.StatusBadRequest, err.Error())
			return
		}
		escribirError(w, http.StatusInternalServerError,
			"no pude desconectar esa cuenta: "+err.Error())
		return
	}
	escribirJSON(w, http.StatusOK, map[string]any{"desconectada": true})
}

func (c *ControladorApps) Callback(w http.ResponseWriter, r *http.Request) {
	if c.Apps == nil {
		escribirError(w, http.StatusServiceUnavailable, "las apps no estan configuradas")
		return
	}

	if motivo := r.URL.Query().Get("error"); motivo != "" {
		escribirError(w, http.StatusBadRequest,
			"el proveedor rechazo la autorizacion: "+motivo)
		return
	}

	code := r.URL.Query().Get("code")
	state := r.URL.Query().Get("state")

	conexion, err := c.Apps.Callback(r.Context(), code, state)
	if err != nil {
		escribirError(w, http.StatusBadRequest, "no pude completar la conexion")
		return
	}

	if c.WebURL != "" && strings.Contains(r.Header.Get("Accept"), "text/html") {
		destino := strings.TrimRight(c.WebURL, "/") + "/apps?connection=connected&service=" +
			url.QueryEscape(conexion.Slug)
		http.Redirect(w, r, destino, http.StatusFound)
		return
	}

	escribirJSON(w, http.StatusOK, map[string]any{
		"conectada": true,
		"slug":      conexion.Slug,
		"cuenta":    conexion.CuentaMail,
	})
}

func (c *ControladorApps) Revocar(w http.ResponseWriter, r *http.Request) {
	if c.Apps == nil {
		escribirError(w, http.StatusServiceUnavailable, "las apps no estan configuradas")
		return
	}

	slug := chi.URLParam(r, "slug")
	if err := c.Apps.Revocar(r.Context(), c.dueno(), slug); err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude revocar esa app: "+err.Error())
		return
	}
	escribirJSON(w, http.StatusOK, map[string]any{"revocada": true, "slug": slug})
}

func SinEmparejamiento(w http.ResponseWriter, _ *http.Request) {
	escribirError(w, http.StatusNotImplemented,
		"el descubrimiento automático no está disponible: conectá el servidor con su url y su token")
}

func CatalogoVacio(w http.ResponseWriter, _ *http.Request) {
	escribirJSON(w, http.StatusOK, []any{})
}

func SinIcono(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}

func (c *ControladorApps) EstadoDeEmparejamiento(w http.ResponseWriter, _ *http.Request) {
	escribirJSON(w, http.StatusOK, map[string]any{
		"completed": []any{},
		"apps":      []any{},
	})
}

func (c *ControladorApps) CancelarEmparejamiento(w http.ResponseWriter, _ *http.Request) {
	escribirJSON(w, http.StatusOK, map[string]any{"ok": true})
}
