package controladores

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"ros/backend/interno/modelos"
	"ros/backend/interno/repositorios"
)

// Los enrutadores: reglas que deciden quién atiende un chat.
//
// Una regla tiene condiciones (palabras, etiquetas, franja horaria, días) y un
// destino: un agente o la bandeja de una persona.

type ControladorEnrutadores struct {
	Repo    *repositorios.RepoAgentes
	Owner   string
	Agentes interface {
		Listar(ctx context.Context) ([]modelos.Agente, error)
	}
}

func (c *ControladorEnrutadores) Rutas(r chi.Router) {
	r.Get("/api/enrutadores", c.Listar)
	r.Post("/api/enrutadores", c.Crear)
	r.Patch("/api/enrutadores/{id}", c.Editar)
	r.Delete("/api/enrutadores/{id}", c.Borrar)
	r.Post("/api/enrutadores/{id}/reglas", c.CrearRegla)
	r.Patch("/api/enrutadores/reglas/{id}", c.EditarRegla)
	r.Delete("/api/enrutadores/reglas/{id}", c.BorrarRegla)
}

func (c *ControladorEnrutadores) listo(w http.ResponseWriter) bool {
	if c.Repo == nil {
		escribirError(w, http.StatusServiceUnavailable, "los enrutadores no están configurados")
		return false
	}
	return true
}

func idDeEnrutador(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		escribirError(w, http.StatusBadRequest, "id invalido")
		return 0, false
	}
	return id, true
}

func (c *ControladorEnrutadores) Listar(w http.ResponseWriter, r *http.Request) {
	if !c.listo(w) {
		return
	}
	lista, err := c.Repo.Enrutadores(r.Context(), c.Owner)
	if err != nil {
		responderErrorEnrutadores(w, err)
		return
	}
	salida := make([]map[string]any, 0, len(lista))
	for _, e := range lista {
		salida = append(salida, vistaEnrutador(e))
	}
	escribirJSON(w, http.StatusOK, map[string]any{"enrutadores": salida})
}

func (c *ControladorEnrutadores) Crear(w http.ResponseWriter, r *http.Request) {
	if !c.listo(w) {
		return
	}
	var entrada struct {
		Nombre           string `json:"nombre"`
		FallbackAgenteID *int64 `json:"fallbackAgenteId"`
	}
	if err := leerJSON(r, &entrada); err != nil {
		escribirError(w, http.StatusBadRequest, "cuerpo invalido: "+err.Error())
		return
	}
	if strings.TrimSpace(entrada.Nombre) == "" {
		escribirError(w, http.StatusBadRequest, "el enrutador necesita un nombre")
		return
	}
	e, err := c.Repo.CrearEnrutador(r.Context(), modelos.Enrutador{
		OwnerID: c.Owner, Nombre: strings.TrimSpace(entrada.Nombre), Activo: true,
		FallbackAgenteID: entrada.FallbackAgenteID,
	})
	if err != nil {
		responderErrorEnrutadores(w, err)
		return
	}
	escribirJSON(w, http.StatusCreated, vistaEnrutador(e))
}

func (c *ControladorEnrutadores) Editar(w http.ResponseWriter, r *http.Request) {
	if !c.listo(w) {
		return
	}
	id, ok := idDeEnrutador(w, r)
	if !ok {
		return
	}
	var entrada struct {
		Nombre           *string `json:"nombre"`
		Activo           *bool   `json:"activo"`
		FallbackAgenteID *int64  `json:"fallbackAgenteId"`
		QuitarFallback   bool    `json:"quitarFallback"`
	}
	if err := leerJSON(r, &entrada); err != nil {
		escribirError(w, http.StatusBadRequest, "cuerpo invalido: "+err.Error())
		return
	}
	e, err := c.Repo.ActualizarEnrutador(r.Context(), c.Owner, id, repositorios.CambioEnrutador{
		Nombre:           entrada.Nombre,
		Activo:           entrada.Activo,
		FallbackAgenteID: entrada.FallbackAgenteID,
		LimpiarFallback:  entrada.QuitarFallback,
	})
	if err != nil {
		responderErrorEnrutadores(w, err)
		return
	}
	escribirJSON(w, http.StatusOK, vistaEnrutador(e))
}

func (c *ControladorEnrutadores) Borrar(w http.ResponseWriter, r *http.Request) {
	if !c.listo(w) {
		return
	}
	id, ok := idDeEnrutador(w, r)
	if !ok {
		return
	}
	if err := c.Repo.BorrarEnrutador(r.Context(), c.Owner, id); err != nil {
		responderErrorEnrutadores(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// reglaEntrante es el cuerpo que manda la interfaz. Los campos van como
// punteros para distinguir «no lo toques» de «déjalo vacío».
type reglaEntrante struct {
	Prioridad     *int     `json:"prioridad"`
	AgenteID      *int64   `json:"agenteId"`
	PalabrasClave []string `json:"palabrasClave"`
	Etiquetas     []string `json:"etiquetas"`
	Desde         *string  `json:"desde"`
	Hasta         *string  `json:"hasta"`
	Dias          []int    `json:"dias"`
	Zona          *string  `json:"zona"`
	Pausar        *bool    `json:"pausar"`
}

func (c *ControladorEnrutadores) CrearRegla(w http.ResponseWriter, r *http.Request) {
	if !c.listo(w) {
		return
	}
	enrutadorID, ok := idDeEnrutador(w, r)
	if !ok {
		return
	}
	if _, err := c.Repo.EnrutadorPorID(r.Context(), c.Owner, enrutadorID); err != nil {
		responderErrorEnrutadores(w, err)
		return
	}
	var entrada reglaEntrante
	if err := leerJSON(r, &entrada); err != nil {
		escribirError(w, http.StatusBadRequest, "cuerpo invalido: "+err.Error())
		return
	}
	regla, err := c.repoRegla(r.Context(), enrutadorID, entrada)
	if err != nil {
		responderErrorEnrutadores(w, err)
		return
	}
	guardada, err := c.Repo.CrearRegla(r.Context(), regla)
	if err != nil {
		responderErrorEnrutadores(w, err)
		return
	}
	escribirJSON(w, http.StatusCreated, vistaRegla(guardada))
}

func (c *ControladorEnrutadores) EditarRegla(w http.ResponseWriter, r *http.Request) {
	if !c.listo(w) {
		return
	}
	id, ok := idDeEnrutador(w, r)
	if !ok {
		return
	}
	var entrada reglaEntrante
	if err := leerJSON(r, &entrada); err != nil {
		escribirError(w, http.StatusBadRequest, "cuerpo invalido: "+err.Error())
		return
	}
	regla, err := c.repoRegla(r.Context(), 0, entrada)
	if err != nil {
		responderErrorEnrutadores(w, err)
		return
	}
	guardada, err := c.Repo.ActualizarRegla(r.Context(), c.Owner, id, regla)
	if err != nil {
		responderErrorEnrutadores(w, err)
		return
	}
	escribirJSON(w, http.StatusOK, vistaRegla(guardada))
}

func (c *ControladorEnrutadores) BorrarRegla(w http.ResponseWriter, r *http.Request) {
	if !c.listo(w) {
		return
	}
	id, ok := idDeEnrutador(w, r)
	if !ok {
		return
	}
	if err := c.Repo.BorrarRegla(r.Context(), c.Owner, id); err != nil {
		responderErrorEnrutadores(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// repoRegla valida el destino: o un agente, o la bandeja de una persona.
func (c *ControladorEnrutadores) repoRegla(ctx context.Context, enrutadorID int64,
	entrada reglaEntrante) (modelos.ReglaDeEnrutador, error) {

	regla := modelos.ReglaDeEnrutador{
		EnrutadorID:   enrutadorID,
		AgenteID:      entrada.AgenteID,
		PalabrasClave: limpiarListas(entrada.PalabrasClave),
		Etiquetas:     limpiarListas(entrada.Etiquetas),
		Dias:          entrada.Dias,
	}
	if entrada.Prioridad != nil {
		regla.Prioridad = *entrada.Prioridad
	}
	if entrada.Desde != nil {
		regla.Desde = strings.TrimSpace(*entrada.Desde)
	}
	if entrada.Hasta != nil {
		regla.Hasta = strings.TrimSpace(*entrada.Hasta)
	}
	if entrada.Zona != nil {
		regla.Zona = strings.TrimSpace(*entrada.Zona)
	}
	if entrada.Pausar != nil {
		regla.Pausar = *entrada.Pausar
	}
	if regla.Pausar {
		// a una persona: no lleva agente, aunque venga uno.
		regla.AgenteID = nil
		return regla, nil
	}
	if regla.AgenteID == nil {
		return modelos.ReglaDeEnrutador{}, ErrReglaSinDestino
	}
	if _, err := c.Repo.PorID(ctx, c.Owner, *regla.AgenteID); err != nil {
		return modelos.ReglaDeEnrutador{}, err
	}
	return regla, nil
}

func limpiarListas(lista []string) []string {
	salida := make([]string, 0, len(lista))
	for _, s := range lista {
		if s = strings.TrimSpace(s); s != "" {
			salida = append(salida, s)
		}
	}
	return salida
}

func vistaEnrutador(e modelos.Enrutador) map[string]any {
	reglas := make([]map[string]any, 0, len(e.Detalle))
	for _, r := range e.Detalle {
		reglas = append(reglas, vistaRegla(r))
	}
	return map[string]any{
		"id":               e.ID,
		"nombre":           e.Nombre,
		"activo":           e.Activo,
		"fallbackAgenteId": e.FallbackAgenteID,
		"reglas":           reglas,
		"totalReglas":      e.Reglas,
		"creado":           e.Creado,
	}
}

func vistaRegla(r modelos.ReglaDeEnrutador) map[string]any {
	return map[string]any{
		"id":            r.ID,
		"enrutadorId":   r.EnrutadorID,
		"prioridad":     r.Prioridad,
		"agenteId":      r.AgenteID,
		"palabrasClave": listaSeguraDeTexto(r.PalabrasClave),
		"etiquetas":     listaSeguraDeTexto(r.Etiquetas),
		"desde":         r.Desde,
		"hasta":         r.Hasta,
		"dias":          listaSeguraDeEnteros(r.Dias),
		"zona":          r.Zona,
		"pausar":        r.Pausar,
	}
}

func listaSeguraDeTexto(lista []string) []string {
	if lista == nil {
		return []string{}
	}
	return lista
}

func listaSeguraDeEnteros(lista []int) []int {
	if lista == nil {
		return []int{}
	}
	return lista
}

// ErrReglaSinDestino = una regla que no manda a ningún sitio no es una regla.
var ErrReglaSinDestino = errors.New("la regla no tiene destino")

func responderErrorEnrutadores(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrReglaSinDestino):
		escribirError(w, http.StatusBadRequest,
			"una regla tiene que ir a un agente o a una persona")
	case errors.Is(err, repositorios.ErrEnrutadorNoExiste):
		escribirError(w, http.StatusNotFound, "ese enrutador no existe")
	case errors.Is(err, repositorios.ErrReglaNoExiste):
		escribirError(w, http.StatusNotFound, "esa regla no existe")
	case errors.Is(err, repositorios.ErrAgenteNoExiste):
		escribirError(w, http.StatusNotFound, "ese agente no existe")
	default:
		escribirError(w, http.StatusInternalServerError, "no pude completar la operación")
	}
}
