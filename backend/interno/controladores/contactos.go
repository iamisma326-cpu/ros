package controladores

import (
	"errors"
	"net/http"
	"net/url"

	"github.com/go-chi/chi/v5"

	"ros/backend/interno/repositorios"
	"ros/backend/interno/servicios"
)

// ControladorContactos expone la ficha del contacto y lo que se puede cambiar en
// ella. Igual que en ventas: aqui se valida y se responde, las reglas estan en
// servicios.ServicioContactos.

type ControladorContactos struct {
	Contactos *servicios.ServicioContactos
}

func (c *ControladorContactos) Rutas(r chi.Router) {
	r.Get("/api/contactos/{jid}", c.Ficha)
	r.Patch("/api/contactos/{jid}", c.Actualizar)
}

func (c *ControladorContactos) listo(w http.ResponseWriter) bool {
	if c.Contactos == nil {
		escribirError(w, http.StatusServiceUnavailable, "los contactos no estan configurados")
		return false
	}
	return true
}

// jidDeRuta viene escapado porque un jid lleva '@' y ':': sin PathUnescape,
// "51999888777@s.whatsapp.net" llega cortado.
func jidDeRuta(r *http.Request) string {
	bruto := chi.URLParam(r, "jid")
	if limpio, err := url.PathUnescape(bruto); err == nil {
		return limpio
	}
	return bruto
}

func (c *ControladorContactos) Ficha(w http.ResponseWriter, r *http.Request) {
	if !c.listo(w) {
		return
	}
	ficha, err := c.Contactos.Ficha(r.Context(), jidDeRuta(r))
	if err != nil {
		responderErrorContactos(w, err)
		return
	}
	escribirJSON(w, http.StatusOK, vistaFicha(ficha))
}

func (c *ControladorContactos) Actualizar(w http.ResponseWriter, r *http.Request) {
	if !c.listo(w) {
		return
	}
	var entrada struct {
		Numero    *string        `json:"numero"`
		Nombre    *string        `json:"nombre"`
		Alias     *string        `json:"alias"`
		Notas     *string        `json:"notas"`
		Bloqueado *bool          `json:"bloqueado"`
		Recusa    *bool          `json:"recusa"`
		Campos    map[string]any `json:"campos"`
	}
	if err := leerJSON(r, &entrada); err != nil {
		escribirError(w, http.StatusBadRequest, "cuerpo invalido: "+err.Error())
		return
	}

	contacto, err := c.Contactos.Actualizar(r.Context(), jidDeRuta(r), repositorios.CambioContacto{
		Numero:    entrada.Numero,
		Nombre:    entrada.Nombre,
		Alias:     entrada.Alias,
		Notas:     entrada.Notas,
		Bloqueado: entrada.Bloqueado,
		Recusa:    entrada.Recusa,
		Campos:    entrada.Campos,
	})
	if err != nil {
		responderErrorContactos(w, err)
		return
	}
	escribirJSON(w, http.StatusOK, vistaFichaContacto(contacto))
}

func vistaFichaContacto(c repositorios.Contacto) map[string]any {
	vista := map[string]any{
		"jid":       c.JID,
		"empresaId": c.EmpresaID,
		"numero":    c.Numero,
		"nombre":    c.Nombre,
		"alias":     c.Alias,
		"notas":     c.Notas,
		"bloqueado": c.Bloqueado,
		"campos":    c.Campos,
		"creado":    c.Creado,
	}
	if c.Recusa != nil {
		vista["recusa"] = c.Recusa
	} else {
		vista["recusa"] = nil
	}
	return vista
}

func vistaFicha(f servicios.FichaContacto) map[string]any {
	negocios := make([]map[string]any, 0, len(f.Negocios))
	for _, n := range f.Negocios {
		negocios = append(negocios, vistaNegocio(n))
	}

	actividades := make([]map[string]any, 0, len(f.Actividades))
	for _, a := range f.Actividades {
		actividades = append(actividades, vistaActividad(a))
	}

	mensajes := make([]map[string]any, 0, len(f.Mensajes))
	for _, m := range f.Mensajes {
		mensajes = append(mensajes, map[string]any{
			"msgId":   m.MsgID,
			"desdeMi": m.DesdeMi,
			"momento": m.Momento,
			"texto":   m.Texto,
			"tipo":    m.Tipo,
		})
	}

	return map[string]any{
		"contacto":       vistaFichaContacto(f.Contacto),
		"negocios":       negocios,
		"actividades":    actividades,
		"mensajes":       mensajes,
		"puedeResponder": f.PuedeResponder,
		"motivoDelVeto":  f.MotivoDelVeto,
	}
}

func responderErrorContactos(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, servicios.ErrSinDireccion):
		escribirError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, repositorios.ErrContactoNoExiste):
		escribirError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, servicios.ErrTelefonoInvalido),
		errors.Is(err, repositorios.ErrTelefonoDeOtro):
		escribirError(w, http.StatusConflict, err.Error())
	default:
		escribirError(w, http.StatusInternalServerError, "no pude completar la operacion")
	}
}
