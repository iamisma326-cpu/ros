// vinculacion: el frontend pide un QR y lo dibuja. el sondeo es por polling
// cada 2 s porque el codigo cambia cada ~20 s, no hace falta SSE aquí.
package controladores

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"crm-wa/backend/interno/canal"
)

type ControladorVinculacion struct {
	WA      canal.Transporte
	Buffer  *canal.BufferQR
	Vincula func(ctx *http.Request) error
}

func (c *ControladorVinculacion) Rutas(r chi.Router) {
	r.Get("/api/vinculacion/estado", c.Estado)
	r.Post("/api/vinculacion/qr", c.PedirQR)
	r.Get("/api/vinculacion/qr", c.VerQR)
}

func (c *ControladorVinculacion) Estado(w http.ResponseWriter, _ *http.Request) {
	e := c.WA.Estado()
	escribirJSON(w, http.StatusOK, map[string]any{
		"vinculado":   e.Vinculado,
		"conectado":   e.Conectado,
		"numero":      e.Numero,
		"ultimoError": e.UltimoError,
	})
}

// PedirQR arranca el flujo de vinculacion. whatsapp emite un codigo nuevo
// cada ~20 s; el frontend vuelve a pedir este endpoint si caduca.
func (c *ControladorVinculacion) PedirQR(w http.ResponseWriter, r *http.Request) {
	if c.WA.Estado().Vinculado {
		escribirError(w, http.StatusConflict, "ya hay una sesion vinculada")
		return
	}
	if err := c.Vincula(r); err != nil {
		escribirError(w, http.StatusInternalServerError, err.Error())
		return
	}

	// el primer codigo tarda un momento en llegar
	codigo, listo := c.esperarCodigo(8 * time.Second)
	if !listo {
		escribirError(w, http.StatusGatewayTimeout, "whatsapp no emitio el QR")
		return
	}
	escribirJSON(w, http.StatusOK, map[string]string{"qr": codigo})
}

// VerQR devuelve el codigo vigente sin volver a conectar.
func (c *ControladorVinculacion) VerQR(w http.ResponseWriter, _ *http.Request) {
	codigo, listo := c.Buffer.Obtener(25 * time.Second)
	if !listo {
		escribirError(w, http.StatusNotFound, "no hay QR vigente")
		return
	}
	escribirJSON(w, http.StatusOK, map[string]string{"qr": codigo})
}

func (c *ControladorVinculacion) esperarCodigo(limite time.Duration) (string, bool) {
	corte := time.Now().Add(limite)
	for time.Now().Before(corte) {
		if codigo, listo := c.Buffer.Obtener(25 * time.Second); listo {
			return codigo, true
		}
		time.Sleep(100 * time.Millisecond)
	}
	return "", false
}
