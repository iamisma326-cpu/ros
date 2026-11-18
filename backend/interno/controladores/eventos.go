package controladores

import (
	"fmt"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"ros/backend/interno/servicios"
)

type ControladorEventos struct {
	Difusor *servicios.Difusor
}

func (c *ControladorEventos) Rutas(r chi.Router) {
	r.Get("/api/eventos", c.Transmitir)
}

const (
	latido     = 20 * time.Second
	vidaMaxima = 30 * time.Minute
)

func (c *ControladorEventos) Transmitir(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		escribirError(w, http.StatusInternalServerError, "el servidor no soporta streaming")
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()

	eventos, baja := c.Difusor.Suscribir()
	defer baja()

	fmt.Fprintf(w, "event: listo\ndata: {}\n\n")
	flusher.Flush()

	ticker := time.NewTicker(latido)
	defer ticker.Stop()

	limite := time.NewTimer(vidaMaxima)
	defer limite.Stop()

	for {
		select {
		case <-r.Context().Done():
			return

		case cuerpo, vivo := <-eventos:
			if !vivo {
				return
			}
			fmt.Fprintf(w, "event: cambio\ndata: %s\n\n", cuerpo)
			flusher.Flush()

		case <-ticker.C:
			fmt.Fprint(w, ": latido\n\n")
			flusher.Flush()

		case <-limite.C:
			return
		}
	}
}
