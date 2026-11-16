// apps: el catalogo de integraciones y el baile de oauth.
//
// `GET /api/apps/callback` es PUBLICO: el proveedor no manda cookies. la
// seguridad es el `state`, que se gasta una sola vez y dura 15 minutos.
package controladores

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"ros/backend/interno/servicios"
)

type ControladorApps struct {
	Apps *servicios.ServicioApps
	// OwnerID es el dueño de las conexiones. vacio = "dueno"
	OwnerID string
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
	r.Post("/api/apps/{slug}/revocar", c.Revocar)

	// --- rutas que la pantalla de apps pide al conectar ---
	//
	// nod conecta apps abriendo un navegador propio y leyendo el enlace de
	// emparejamiento; ros no tiene navegador (se descartó por RAM, §1.4 del
	// plan). las respuestas dicen eso con la forma correcta, para que la
	// pantalla no se quede esperando para siempre.
	r.Get("/api/apps/catalog", CatalogoVacio)
	r.Post("/api/apps/mcp", SinNavegador)
	r.Post("/api/apps/setup-status", c.EstadoDeEmparejamiento)
	r.Post("/api/apps/setup-cancel", c.CancelarEmparejamiento)
	r.Post("/api/apps/setup-return", c.CancelarEmparejamiento)
	r.Get("/api/apps/{slug}/icon", SinIcono)
	r.Get("/api/apps/discovery/{id}", SinNavegador)
	r.Post("/api/apps/discovery/{id}/authorize", SinNavegador)
	r.Post("/api/apps/discovery/{id}/complete", SinNavegador)
	r.Post("/api/apps/discovery/{id}/instance", SinNavegador)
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
	r.Post("/api/apps/{slug}/revocar", apagado)
	r.Get("/api/apps/catalog", func(w http.ResponseWriter, _ *http.Request) {
		escribirJSON(w, http.StatusOK, []any{})
	})
	r.Post("/api/apps/mcp", apagado)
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
		estado := "not_configured"
		switch {
		case e.Conectada:
			estado = "connected"
		case e.Configurada:
			estado = "disconnected"
		}
		fila := map[string]any{
			"slug":            e.App.Slug,
			"name":            e.App.Nombre,
			"description":     e.App.Transporte,
			"status":          estado,
			"triggersEnabled": false,
		}
		if e.Cuenta != "" {
			fila["accountName"] = e.Cuenta
		}
		if e.UltimoError != "" {
			fila["error"] = e.UltimoError
		}
		out = append(out, fila)
	}
	escribirJSON(w, http.StatusOK, out)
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
		escribirError(w, http.StatusBadRequest, "no pude revocar esa app")
		return
	}
	escribirJSON(w, http.StatusOK, map[string]any{"revocada": true, "slug": slug})
}

// SinNavegador es la respuesta de todo lo que necesita abrir un navegador para
// emparejar una app. no se inventa un estado: se dice que no se puede y por qué.
func SinNavegador(w http.ResponseWriter, _ *http.Request) {
	escribirError(w, http.StatusNotImplemented,
		"conectar apps automáticamente necesita un navegador, y ros no lo incluye: "+
			"conectá la app con su token desde el panel del proveedor")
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
