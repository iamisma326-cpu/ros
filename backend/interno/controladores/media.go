package controladores

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"ros/backend/interno/repositorios"
	"ros/backend/interno/servicios"
)

type ControladorMedia struct {
	Media *servicios.ServicioMedia
}

func (c *ControladorMedia) Rutas(r chi.Router) {
	r.Get("/api/media/{jid}/{msgId}", c.Servir)
	r.Get("/api/media/{jid}", c.DelChat)
	r.Get("/api/media/estado/resumen", c.Resumen)
}

func (c *ControladorMedia) Servir(w http.ResponseWriter, r *http.Request) {
	jid, err := url.PathUnescape(chi.URLParam(r, "jid"))
	if err != nil || jid == "" {
		escribirError(w, http.StatusBadRequest, "jid invalido")
		return
	}
	msgID, err := url.PathUnescape(chi.URLParam(r, "msgId"))
	if err != nil || msgID == "" {
		escribirError(w, http.StatusBadRequest, "msgId invalido")
		return
	}
	if c.Media == nil {
		escribirError(w, http.StatusNotImplemented, "sin servicio de media")
		return
	}

	m, err := c.Media.Abrir(r.Context(), jid, msgID)
	if err != nil {
		switch {
		case errors.Is(err, repositorios.ErrSinTabla):
			escribirError(w, http.StatusNotImplemented, "los adjuntos aun no estan habilitados")
		case errors.Is(err, pgx.ErrNoRows):
			escribirError(w, http.StatusNotFound, "no hay adjunto para ese mensaje")
		default:
			escribirError(w, http.StatusBadGateway, err.Error())
		}
		return
	}

	if len(m.Contenido) == 0 {
		escribirError(w, http.StatusNotFound, "el adjunto esta vacio")
		return
	}

	tipo := m.MIME
	if tipo == "" {
		tipo = "application/octet-stream"
	}
	w.Header().Set("Content-Type", tipo)
	w.Header().Set("Content-Length", strconv.Itoa(len(m.Contenido)))
	w.Header().Set("Cache-Control", "private, max-age=86400, immutable")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if m.Nombre != "" {
		w.Header().Set("Content-Disposition", "inline; filename*=UTF-8''"+url.PathEscape(m.Nombre))
	}

	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(m.Contenido)
}

func (c *ControladorMedia) DelChat(w http.ResponseWriter, r *http.Request) {
	jid, err := url.PathUnescape(chi.URLParam(r, "jid"))
	if err != nil || jid == "" {
		escribirError(w, http.StatusBadRequest, "jid invalido")
		return
	}
	if c.Media == nil || c.Media.Repo == nil {
		escribirError(w, http.StatusNotImplemented, "sin servicio de media")
		return
	}

	limite := 50
	if v := r.URL.Query().Get("limite"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			limite = n
		}
	}

	lista, err := c.Media.Repo.DelChat(r.Context(), jid, limite)
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude leer los adjuntos")
		return
	}
	escribirJSON(w, http.StatusOK, lista)
}

func (c *ControladorMedia) Resumen(w http.ResponseWriter, r *http.Request) {
	if c.Media == nil {
		escribirError(w, http.StatusNotImplemented, "sin servicio de media")
		return
	}

	total, pendientes, err := c.Media.PendientesPorBajar(r.Context())
	if err != nil {
		escribirError(w, http.StatusInternalServerError, "no pude contar los adjuntos")
		return
	}
	escribirJSON(w, http.StatusOK, map[string]any{
		"total":      total,
		"pendientes": pendientes,
	})
}
