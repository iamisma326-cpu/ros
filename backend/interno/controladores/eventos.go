// SSE. el heartbeat no es opcional: detras de Railway un proxy cierra la
// conexion si pasa mucho tiempo sin bytes, y el cliente no se enteraria.
package controladores

import (
	"fmt"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"crm-wa/backend/interno/servicios"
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
	// http.Flusher es obligatorio para SSE; sin esto todo se queda en el buffer
	flusher, ok := w.(http.Flusher)
	if !ok {
		escribirError(w, http.StatusInternalServerError, "el servidor no soporta streaming")
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	// sin esto nginx y similares acumulan la respuesta
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()

	eventos, baja := c.Difusor.Suscribir()
	defer baja()

	// el navegador reconecta solo; esto solo avisa de que el canal vive
	fmt.Fprintf(w, "event: listo\ndata: {}\n\n")
	flusher.Flush()

	ticker := time.NewTicker(latido)
	defer ticker.Stop()

	limite := time.NewTimer(vidaMaxima)
	defer limite.Stop()

	for {
		select {
		case <-r.Context().Done():
			return // el cliente se fue

		case cuerpo, vivo := <-eventos:
			if !vivo {
				return
			}
			fmt.Fprintf(w, "event: cambio\ndata: %s\n\n", cuerpo)
			flusher.Flush()

		case <-ticker.C:
			// un comentario SSE mantiene viva la conexion sin disparar handlers
			fmt.Fprint(w, ": latido\n\n")
			flusher.Flush()

		case <-limite.C:
			// se corta a proposito para que el cliente renueve el token
			return
		}
	}
}
