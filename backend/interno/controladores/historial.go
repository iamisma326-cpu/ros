// historial: pedir al telefono los mensajes viejos de un chat.
// sin esto, un servidor que arranca sin historial guardado se queda sin pasado.
package controladores

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"crm-wa/backend/interno/servicios"
)

type PedirHistorial func(chatJID, msgID string, desdeMi bool, momento time.Time, cuantos int) error

type ControladorHistorial struct {
	Pedir PedirHistorial
	// Exportar opcional: si viene, se puede pedir el historial de todos
	// los chats de una vez en vez de uno por uno
	Exportar *servicios.Exportador
}

func (c *ControladorHistorial) Rutas(r chi.Router) {
	r.Post("/api/historial/pedir", c.PedirHistorial)
	r.Post("/api/historial/exportar", c.ExportarTodo)
}

// ExportarTodo pide un bloque viejo de cada chat de una vez.
//
// responde 202 y no espera: cada bloque llega despues como HistorySync. para
// ir mas atras hay que volver a llamar, porque el ancla cambia cuando entra lo
// que se acaba de pedir. no se puede dejar en bucle aqui: la respuesta tarda
// minutos y la peticion HTTP no.
func (c *ControladorHistorial) ExportarTodo(w http.ResponseWriter, r *http.Request) {
	if c.Exportar == nil {
		escribirError(w, http.StatusNotImplemented, "este transporte no permite exportar el historial")
		return
	}

	if corriendo, _ := c.Exportar.Progreso(); corriendo {
		escribirError(w, http.StatusConflict, "ya hay una exportacion en marcha")
		return
	}

	cuantos := 50
	if v := r.URL.Query().Get("cuantos"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			cuantos = n
		}
	}

	// el contexto del cliente muere al responder; la exportacion tiene que
	// seguir viva, asi que hereda valores pero no la cancelacion
	ctx := context.WithoutCancel(r.Context())
	go func() {
		if _, err := c.Exportar.UnaPasada(ctx, cuantos); err != nil {
			slog.Warn("la exportacion fallo", "error", err)
		}
	}()

	escribirJSON(w, http.StatusAccepted, map[string]string{
		"estado":  "exportando",
		"detalle": "cada bloque llega en segundo plano; vuelve a llamar para ir mas atras",
	})
}

type peticionHistorial struct {
	ChatJID string `json:"chatJid"`
	MsgID   string `json:"msgId"`
	DesdeMi bool   `json:"desdeMi"`
	Momento string `json:"momento"` // RFC3339
	Cuantos int    `json:"cuantos"`
}

func (c *ControladorHistorial) PedirHistorial(w http.ResponseWriter, r *http.Request) {
	var p peticionHistorial
	if err := leerJSON(r, &p); err != nil {
		escribirError(w, http.StatusBadRequest, "json invalido")
		return
	}
	if p.ChatJID == "" || p.MsgID == "" {
		escribirError(w, http.StatusBadRequest, "chatJid y msgId son obligatorios")
		return
	}
	if c.Pedir == nil {
		escribirError(w, http.StatusNotImplemented, "este transporte no permite pedir historial")
		return
	}

	momento := time.Now().UTC()
	if p.Momento != "" {
		if t, err := time.Parse(time.RFC3339, p.Momento); err == nil {
			momento = t
		}
	}

	// se responde 202: el telefono contesta despues, por el gancho del SSE
	if err := c.Pedir(p.ChatJID, p.MsgID, p.DesdeMi, momento, p.Cuantos); err != nil {
		escribirError(w, http.StatusBadGateway, err.Error())
		return
	}
	escribirJSON(w, http.StatusAccepted, map[string]string{"estado": "pedido"})
}
