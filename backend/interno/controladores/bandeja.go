package controladores

import (
	"net/http"
	"net/url"
	"strconv"

	"github.com/go-chi/chi/v5"

	"ros/backend/interno/repositorios"
	"ros/backend/interno/servicios"
)

type ControladorBandeja struct {
	Bandeja  *servicios.ServicioBandeja
	Mensajes *repositorios.RepoMensajes
	Nombres  *servicios.ServicioNombres
}

func (c *ControladorBandeja) Rutas(r chi.Router) {
	r.Get("/api/bandeja/hoy", c.DelDia)
	r.Get("/api/hilos/{jid}", c.Hilo)
	r.Post("/api/nombres/rellenar", c.RellenarNombres)
}

func (c *ControladorBandeja) RellenarNombres(w http.ResponseWriter, r *http.Request) {
	if c.Nombres == nil {
		escribirError(w, http.StatusNotImplemented, "sin servicio de nombres")
		return
	}

	puestos, err := c.Nombres.Rellenar(r.Context())
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude rellenar los nombres")
		return
	}
	escribirJSON(w, http.StatusOK, map[string]any{"actualizados": puestos})
}

func (c *ControladorBandeja) DelDia(w http.ResponseWriter, r *http.Request) {
	zona := r.URL.Query().Get("zona")
	if zona == "" {
		zona = "UTC"
	}

	filas, err := c.Bandeja.DelDia(r.Context(), zona)
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude leer la bandeja")
		return
	}
	escribirJSON(w, http.StatusOK, filas)
}

func (c *ControladorBandeja) Hilo(w http.ResponseWriter, r *http.Request) {
	jid, err := url.PathUnescape(chi.URLParam(r, "jid"))
	if err != nil || jid == "" {
		escribirError(w, http.StatusBadRequest, "jid invalido")
		return
	}

	limite := 50
	if v := r.URL.Query().Get("limite"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			limite = n
		}
	}

	mensajes, err := c.Mensajes.Hilo(r.Context(), jid, limite)
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude leer el hilo")
		return
	}
	escribirJSON(w, http.StatusOK, mensajes)
}
