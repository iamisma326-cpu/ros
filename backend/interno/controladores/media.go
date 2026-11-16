// media: servir un adjunto al navegador.
//
// la primera vez baja el archivo de whatsapp y lo guarda; las siguientes lo
// saca de la base. el navegador recibe el Content-Type real para poder pintar
// la foto o el reproductor de audio sin adivinar.
package controladores

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"crm-wa/backend/interno/repositorios"
	"crm-wa/backend/interno/servicios"
)

type ControladorMedia struct {
	Media *servicios.ServicioMedia
}

func (c *ControladorMedia) Rutas(r chi.Router) {
	r.Get("/api/media/{jid}/{msgId}", c.Servir)
	r.Get("/api/media/{jid}", c.DelChat)
	r.Get("/api/media/estado/resumen", c.Resumen)
}

// Servir devuelve los bytes del adjunto.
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
			// el motivo real ayuda: "ya no lo tengo en memoria" es distinto de
			// "whatsapp no contesta", y el usuario debe poder distinguirlos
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
		// sin mime, el navegador se niega a pintar ciertas cosas. binario es
		// lo honesto cuando no sabemos
		tipo = "application/octet-stream"
	}
	w.Header().Set("Content-Type", tipo)
	w.Header().Set("Content-Length", strconv.Itoa(len(m.Contenido)))
	// cache: una foto de whatsapp no cambia nunca, asi que se puede guardar
	w.Header().Set("Cache-Control", "private, max-age=86400, immutable")
	// nunca ejecutar como html: un documento subido no debe correr scripts
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if m.Nombre != "" {
		w.Header().Set("Content-Disposition", "inline; filename*=UTF-8''"+url.PathEscape(m.Nombre))
	}

	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(m.Contenido)
}

// DelChat lista los adjuntos de un chat, sin bytes.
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

// Resumen dice cuantos adjuntos hay y cuantos faltan por bajar. sirve para ver
// si el almacenamiento se esta yendo de las manos.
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
