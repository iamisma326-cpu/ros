package controladores

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"ros/backend/interno/modelos"
	"ros/backend/interno/repositorios"
	"ros/backend/interno/servicios"
)

// Las tareas del crm por HTTP.
//
// Ojo con el nombre: /api/tasks ya existe y son los turnos del agente (la
// "Agenda" de la interfaz). Esto es otra cosa —lo que hay que hacer con un
// cliente— y por eso vive en /api/tareas, en español, como `tareas` en la base.
// Dos recursos distintos con nombres distintos; llamarlos igual seria un error
// que se descubre en produccion.

type ControladorTareas struct {
	Tareas  *servicios.ServicioTareas
	OwnerID string
	Zona    string
}

// ubicacion es la zona del dueno. Una fecha sin hora significa "hasta el final
// de ese dia DONDE ESTA EL DUENO": guardarla en UTC moveria el vencimiento cinco
// horas y una tarea del dia 1 venceria el 31 por la tarde.
func (c *ControladorTareas) ubicacion() *time.Location {
	if loc, err := time.LoadLocation(c.Zona); err == nil {
		return loc
	}
	return time.UTC
}

func (c *ControladorTareas) Rutas(r chi.Router) {
	r.Get("/api/tareas", c.Listar)
	r.Post("/api/tareas", c.Crear)
	r.Patch("/api/tareas/{id}", c.Editar)
	r.Post("/api/tareas/{id}/terminar", c.Terminar)
	r.Post("/api/tareas/{id}/cancelar", c.Cancelar)
}

func (c *ControladorTareas) listo(w http.ResponseWriter) bool {
	if c.Tareas == nil {
		escribirError(w, http.StatusServiceUnavailable, "las tareas no estan configuradas")
		return false
	}
	return true
}

func (c *ControladorTareas) Listar(w http.ResponseWriter, r *http.Request) {
	if !c.listo(w) {
		return
	}
	abiertas := r.URL.Query().Get("abiertas") != "false"
	negocio := strings.TrimSpace(r.URL.Query().Get("negocio"))
	contacto := strings.TrimSpace(r.URL.Query().Get("contacto"))

	var (
		tareas []modelos.Tarea
		err    error
	)
	if negocio != "" {
		tareas, err = c.Tareas.DelNegocio(r.Context(), negocio, abiertas, 100)
	} else if contacto != "" {
		tareas, err = c.Tareas.DelContacto(r.Context(), contacto, abiertas, 100)
	} else {
		tareas, err = c.Tareas.Listar(r.Context(), abiertas, 100)
	}
	if err != nil {
		responderErrorTareas(w, err)
		return
	}
	salida := make([]map[string]any, 0, len(tareas))
	for _, t := range tareas {
		salida = append(salida, vistaTarea(t))
	}
	escribirJSON(w, http.StatusOK, map[string]any{"tareas": salida})
}

func (c *ControladorTareas) Crear(w http.ResponseWriter, r *http.Request) {
	if !c.listo(w) {
		return
	}
	var entrada struct {
		Titulo      string `json:"titulo"`
		Detalle     string `json:"detalle"`
		Vence       string `json:"vence"`
		Recurrencia string `json:"recurrencia"`
		Negocio     string `json:"negocio"`
		ChatJID     string `json:"chatJid"`
	}
	if err := leerJSON(r, &entrada); err != nil {
		escribirError(w, http.StatusBadRequest, "cuerpo invalido")
		return
	}

	vence, err := c.fechaDeTarea(entrada.Vence)
	if err != nil {
		escribirError(w, http.StatusBadRequest, "la fecha tiene que ser AAAA-MM-DD o un instante RFC3339")
		return
	}

	tarea, err := c.Tareas.Crear(r.Context(), servicios.NuevaTarea{
		Titulo:      entrada.Titulo,
		Detalle:     entrada.Detalle,
		Vence:       vence,
		Recurrencia: entrada.Recurrencia,
		NegocioUUID: entrada.Negocio,
		ChatJID:     entrada.ChatJID,
	})
	if err != nil {
		responderErrorTareas(w, err)
		return
	}
	escribirJSON(w, http.StatusCreated, vistaTarea(tarea))
}

func (c *ControladorTareas) Editar(w http.ResponseWriter, r *http.Request) {
	if !c.listo(w) {
		return
	}
	id, ok := idDeRuta(w, r)
	if !ok {
		return
	}
	// un parche de verdad: lo que no viene, no se toca. Por eso los punteros:
	// la diferencia entre "no lo mandes" y "mandalo vacio" es justo lo que se
	// pierde con strings planos, y es lo que borra datos sin querer.
	var entrada struct {
		Titulo      *string `json:"titulo"`
		Detalle     *string `json:"detalle"`
		Vence       *string `json:"vence"`
		Recurrencia *string `json:"recurrencia"`
	}
	if err := leerJSON(r, &entrada); err != nil {
		escribirError(w, http.StatusBadRequest, "cuerpo invalido")
		return
	}

	cambio := servicios.CambioTarea{
		Titulo:      entrada.Titulo,
		Detalle:     entrada.Detalle,
		Recurrencia: entrada.Recurrencia,
	}
	if entrada.Vence != nil {
		fecha, err := c.fechaDeTarea(*entrada.Vence)
		if err != nil {
			escribirError(w, http.StatusBadRequest, "la fecha tiene que ser AAAA-MM-DD o un instante RFC3339")
			return
		}
		cambio.Vence = &fecha
	}

	tarea, err := c.Tareas.Editar(r.Context(), id, cambio)
	if err != nil {
		responderErrorTareas(w, err)
		return
	}
	escribirJSON(w, http.StatusOK, vistaTarea(tarea))
}

func (c *ControladorTareas) Terminar(w http.ResponseWriter, r *http.Request) {
	c.cerrar(w, r, true)
}

func (c *ControladorTareas) Cancelar(w http.ResponseWriter, r *http.Request) {
	c.cerrar(w, r, false)
}

func (c *ControladorTareas) cerrar(w http.ResponseWriter, r *http.Request, terminar bool) {
	if !c.listo(w) {
		return
	}
	id, ok := idDeRuta(w, r)
	if !ok {
		return
	}

	var (
		tarea modelos.Tarea
		err   error
	)
	if terminar {
		tarea, err = c.Tareas.Terminar(r.Context(), id, "dueno")
	} else {
		tarea, err = c.Tareas.Cancelar(r.Context(), id)
	}
	if err != nil {
		responderErrorTareas(w, err)
		return
	}
	escribirJSON(w, http.StatusOK, vistaTarea(tarea))
}

// fechaDeTarea acepta "2026-09-01" (todo el dia) o un instante RFC3339.
//
// Una fecha sin hora se guarda a las 23:59 del dia del dueno: "vence el 1" no
// significa "vence a las 00:00 del 1", significa que ese dia todavia se puede
// hacer. Guardarlo a medianoche haria que la tarea venciera al empezar el dia y
// el aviso llegara antes de poder hacerla.
func (c *ControladorTareas) fechaDeTarea(texto string) (*time.Time, error) {
	texto = strings.TrimSpace(texto)
	if texto == "" {
		return nil, nil
	}
	if len(texto) == 10 {
		dia, err := time.ParseInLocation("2006-01-02", texto, c.ubicacion())
		if err != nil {
			return nil, err
		}
		fin := time.Date(dia.Year(), dia.Month(), dia.Day(), 23, 59, 0, 0, dia.Location())
		return &fin, nil
	}
	instante, err := time.Parse(time.RFC3339, texto)
	if err != nil {
		return nil, err
	}
	return &instante, nil
}

func vistaTarea(t modelos.Tarea) map[string]any {
	salida := map[string]any{
		"id":          t.ID,
		"titulo":      t.Titulo,
		"detalle":     t.Detalle,
		"estado":      t.Estado,
		"origen":      t.Origen,
		"vence":       t.Vence,
		"cerrada":     t.Cerrada,
		"creada":      t.Creada,
		"negocioId":   t.NegocioID,
		"chatJid":     t.ChatJID,
		"recurrencia": t.Recurrencia,
		"recordada":   t.Recordada,
	}
	return salida
}

func responderErrorTareas(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, servicios.ErrTareaSinTitulo):
		escribirError(w, http.StatusBadRequest, "la tarea necesita un titulo")
	case errors.Is(err, servicios.ErrRecurrenciaInvalida):
		escribirError(w, http.StatusBadRequest, "la recurrencia tiene que ser ninguna, diaria, semanal o mensual")
	case errors.Is(err, servicios.ErrTareaContacto):
		escribirError(w, http.StatusBadRequest, "ese chat no es una conversacion de WhatsApp")
	case errors.Is(err, servicios.ErrTareaNoExiste), errors.Is(err, repositorios.ErrEtapaNoExiste),
		errors.Is(err, repositorios.ErrNegocioNoExiste):
		escribirError(w, http.StatusNotFound, "esa tarea no existe")
	case errors.Is(err, servicios.ErrNegocioInvalido):
		escribirError(w, http.StatusBadRequest, "ese negocio no es un negocio: pasa el uuid que da deal_list")
	case errors.Is(err, servicios.ErrTareaCerrada):
		escribirError(w, http.StatusConflict, "esa tarea ya esta cerrada")
	case errors.Is(err, servicios.ErrNegocioDeOtroDueno):
		escribirError(w, http.StatusNotFound, "ese negocio no existe")
	default:
		var mensaje string
		if err != nil {
			mensaje = err.Error()
		}
		if strings.HasPrefix(mensaje, "una tarea ") {
			escribirError(w, http.StatusBadRequest, mensaje)
			return
		}
		escribirError(w, http.StatusInternalServerError, "no pude con la tarea")
	}
}
