// mensajes: enviar y listar. el envio valida el jid antes de tocar whatsapp
// para no propagar un error raro del socket al usuario.
package controladores

import (
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"crm-wa/backend/interno/canal"
	"crm-wa/backend/interno/modelos"
	"crm-wa/backend/interno/repositorios"
	"crm-wa/backend/interno/servicios"
)

type ControladorMensajes struct {
	WA       canal.Transporte
	Mensajes *repositorios.RepoMensajes
	Difusor  *servicios.Difusor
}

func (c *ControladorMensajes) Rutas(r chi.Router) {
	r.Post("/api/mensajes", c.Enviar)
}

type peticionEnviar struct {
	ChatJID string `json:"chatJid"`
	Texto   string `json:"texto"`
}

func (c *ControladorMensajes) Enviar(w http.ResponseWriter, r *http.Request) {
	var p peticionEnviar
	if err := leerJSON(r, &p); err != nil {
		escribirError(w, http.StatusBadRequest, "json invalido")
		return
	}
	if strings.TrimSpace(p.ChatJID) == "" || strings.TrimSpace(p.Texto) == "" {
		escribirError(w, http.StatusBadRequest, "chatJid y texto son obligatorios")
		return
	}

	id, err := c.WA.Enviar(r.Context(), p.ChatJID, p.Texto)
	if err != nil {
		escribirError(w, http.StatusBadGateway, err.Error())
		return
	}

	// whatsapp no reemite los mensajes propios como evento, asi que se guardan
	// aqui; si no, lo que se envia desde el CRM no aparece en el inbox
	if c.Mensajes != nil {
		guardado, _, err := c.Mensajes.Guardar(r.Context(), modelos.Mensaje{
			MsgID:       id,
			ChatJID:     p.ChatJID,
			AutorJID:    "",
			DesdeMi:     true,
			Momento:     timeNow(),
			Tipo:        "texto",
			Texto:       p.Texto,
			OrigenDatos: "envio",
		})
		if err != nil {
			escribirError(w, http.StatusInternalServerError, err.Error())
			return
		}
		c.Difusor.Publicar(servicios.Difusion{Tipo: "mensaje", Dato: map[string]any{
			"ID": guardado, "MsgID": id, "ChatJID": p.ChatJID,
			"DesdeMi": true, "Texto": p.Texto, "Tipo": "texto",
		}})
	}

	escribirJSON(w, http.StatusOK, map[string]string{"id": id})
}

// timeNow aislado para que los tests puedan fijarlo
func timeNow() time.Time { return time.Now().UTC() }
