// apps: el catalogo de integraciones y el baile de oauth.
//
// `GET /api/apps/callback` es PUBLICO: el proveedor no manda cookies. la
// seguridad es el `state`, que se gasta una sola vez y dura 15 minutos.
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
	Apps *servicios.ServicioApps
	// OwnerID es el dueño de las conexiones. vacio = "dueno"
	OwnerID string
	// WebURL es a donde vuelve el navegador despues de autorizar. vacio = el
	// callback responde json, que es lo que quieren las pruebas
	WebURL string
}

func (c *ControladorApps) dueno() string {
	if c.OwnerID != "" {
		return c.OwnerID
	}
	return "dueno"
}

// Rutas va dentro del candado del token: el dueño desde el panel.
func (c *ControladorApps) Rutas(r chi.Router) {
	r.Get("/api/apps", c.Listar)
	r.Get("/api/apps/{slug}/conectar", c.Conectar)
	r.Post("/api/apps/{slug}/connect", c.ConectarJSON)
	r.Post("/api/apps/{slug}/revocar", c.Revocar)
	r.Post("/api/apps/{slug}/accounts/{id}/disconnect", c.DesconectarCuenta)

	// un servidor mcp propio: la unica via que no depende de registrar una app
	// oauth en cada proveedor
	r.Post("/api/apps/mcp", c.ConectarMCP)

	// composio: un catalogo remoto (1500 apps) detras de una sola clave
	r.Post("/api/apps/composio", c.ConectarComposio)
	r.Post("/api/apps/composio/enlazar", c.EnlazarComposio)

	// el catalogo con el mismo contrato que la lista: la pantalla lo pide
	// aparte y con `[]` se quedaba sin nada que pintar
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

// RutasPublicas va fuera del candado: el proveedor vuelve aqui y no manda
// token. lo unico que protege el endpoint es el `state`.
func (c *ControladorApps) RutasPublicas(r chi.Router) {
	r.Get("/api/apps/callback", c.Callback)
}

// RutasApagadas responde "no configuradas" cuando falta BOVEDA_CLAVE.
//
// sin esto el panel recibe un 404 de chi y parece que la ruta no existe, que
// es peor que decir la verdad: falta una variable de entorno.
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

// RutasApagadasPublicas es el callback cuando falta BOVEDA_CLAVE.
func RutasApagadasPublicas(r chi.Router) {
	r.Get("/api/apps/callback", func(w http.ResponseWriter, _ *http.Request) {
		escribirError(w, http.StatusServiceUnavailable,
			"las apps no están configuradas: falta BOVEDA_CLAVE")
	})
}

// Listar devuelve las apps con el contrato que espera la interfaz: un array
// de Connection, no un objeto {apps}. el react portado hace connections.map
// directamente; con el objeto anterior la pantalla de apps se rompia.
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

// filaDeApp traduce una app al contrato `Connection` de la interfaz.
//
// `connectionId` es lo que la pantalla manda para desconectar una cuenta: sin
// el, el boton de desconectar no tiene a quien apuntar.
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

// Conectar manda al proveedor con un state nuevo.
//
// devuelve 302, no json: el dueño pulsa un boton y el navegador tiene que
// salir de aqui.
func (c *ControladorApps) Conectar(w http.ResponseWriter, r *http.Request) {
	if c.Apps == nil {
		escribirError(w, http.StatusServiceUnavailable, "las apps no estan configuradas")
		return
	}

	slug := chi.URLParam(r, "slug")
	destino, err := c.Apps.AutorizarURL(r.Context(), c.dueno(), slug)
	if err != nil {
		// el mensaje dice que falta; no filtrar detalles del proveedor
		escribirError(w, http.StatusBadRequest, err.Error())
		return
	}
	http.Redirect(w, r, destino, http.StatusFound)
}

// ConectarJSON es la version que pide la pantalla: devuelve la url para que el
// navegador vaya a autorizar.
//
// la pantalla portada de nod esperaba un `attempt` de emparejamiento; sin el,
// salta directo a la url. el campo va vacio a proposito: ros no tiene el
// intermediario que lo emite.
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

// ConectarMCP guarda un servidor mcp propio con su token.
//
// es la respuesta a "no puedo conectar nada": el catalogo solo sirve con apps
// oauth registradas a mano, y esto funciona hoy, sin registrar nada.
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
		// si el servidor contestó pero mal es 502; si el formulario estaba mal
		// es 400, y la pantalla muestra el texto igual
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

// ConectarComposio guarda la clave del catalogo remoto y da de alta lo que ya
// este autorizado alli.
//
// se puede llamar otra vez despues de autorizar una app nueva en composio: no
// duplica nada y añade solo lo que falte.
func (c *ControladorApps) ConectarComposio(w http.ResponseWriter, r *http.Request) {
	if c.Apps == nil {
		escribirError(w, http.StatusServiceUnavailable, "las apps no estan configuradas")
		return
	}

	var entrada struct {
		APIKey string `json:"api_key"`
		// Toolkit es opcional: sirve para los toolkits que no piden
		// autorizacion (composio_search). con el se conecta esa app sola y no
		// hace falta pasar por el enlace.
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

// EnlazarComposio devuelve el enlace para autorizar una app en composio.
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

// estadoDeComposio separa un fallo del formulario (400) de uno de composio
// (502): son dos sitios distintos donde mirar.
func estadoDeComposio(err error) int {
	if errors.Is(err, servicios.ErrComposioClave) {
		return http.StatusBadRequest
	}
	if errors.Is(err, servicios.ErrComposio) {
		return http.StatusBadGateway
	}
	return http.StatusBadRequest
}

// volverA es a donde vuelve el dueno despues de autorizar.
func (c *ControladorApps) volverA() string {
	if c.WebURL == "" {
		return ""
	}
	return strings.TrimRight(c.WebURL, "/") + "/apps"
}

// DesconectarCuenta revoca una cuenta concreta.
func (c *ControladorApps) DesconectarCuenta(w http.ResponseWriter, r *http.Request) {
	if c.Apps == nil {
		escribirError(w, http.StatusServiceUnavailable, "las apps no estan configuradas")
		return
	}
	if err := c.Apps.RevocarCuenta(r.Context(), c.dueno(), chi.URLParam(r, "id")); err != nil {
		// el identificador que llega mal es un fallo de la peticion, no de la
		// app: decirlo evita buscar el problema en el sitio equivocado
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

// Callback canjea el codigo.
//
// es publico por necesidad, asi que no revela nada: si el state no vale, un
// 400 seco.
func (c *ControladorApps) Callback(w http.ResponseWriter, r *http.Request) {
	if c.Apps == nil {
		escribirError(w, http.StatusServiceUnavailable, "las apps no estan configuradas")
		return
	}

	// el proveedor puede rechazar la autorizacion y volver con `error`
	if motivo := r.URL.Query().Get("error"); motivo != "" {
		escribirError(w, http.StatusBadRequest,
			"el proveedor rechazo la autorizacion: "+motivo)
		return
	}

	code := r.URL.Query().Get("code")
	state := r.URL.Query().Get("state")

	conexion, err := c.Apps.Callback(r.Context(), code, state)
	if err != nil {
		// no se detalla si fue el state o el canje: es un endpoint publico
		escribirError(w, http.StatusBadRequest, "no pude completar la conexion")
		return
	}

	// si vuelve un navegador, mandarlo al panel: dejarlo mirando un json
	// despues de autorizar es como se pierde el trabajo hecho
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

// Revocar desconecta una app y borra sus tokens.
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

// SinEmparejamiento responde a las rutas de descubrimiento de nod.
//
// el descubrimiento automático de servidores mcp necesita el intermediario de
// nod (un navegador hosteado aparte); ros lo descartó por ram. la via que si
// funciona es POST /api/apps/mcp con la url y el token.
func SinEmparejamiento(w http.ResponseWriter, _ *http.Request) {
	escribirError(w, http.StatusNotImplemented,
		"el descubrimiento automático necesita el intermediario de nod, que ros no incluye: "+
			"conectá el servidor con su url y su token")
}

// CatalogoVacio: ros no tiene catálogo propio de apps.
func CatalogoVacio(w http.ResponseWriter, _ *http.Request) {
	escribirJSON(w, http.StatusOK, []any{})
}

// SinIcono: no se guardan logotipos; 204 para que la pantalla pinte la inicial.
func SinIcono(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}

// EstadoDeEmparejamiento dice que ningún enlace está completado. la pantalla
// lo consulta en bucle; devolver la forma correcta la deja reintentar sin
// romperse en vez de quedarse en "esperando".
func (c *ControladorApps) EstadoDeEmparejamiento(w http.ResponseWriter, _ *http.Request) {
	escribirJSON(w, http.StatusOK, map[string]any{
		"completed": []any{},
		"apps":      []any{},
	})
}

// CancelarEmparejamiento acepta el aviso y no hace nada: no hay nada abierto.
func (c *ControladorApps) CancelarEmparejamiento(w http.ResponseWriter, _ *http.Request) {
	escribirJSON(w, http.StatusOK, map[string]any{"ok": true})
}
